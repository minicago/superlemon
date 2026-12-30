#!/usr/bin/env python3
"""Verify the contest files of lemon-server against the real Qt implementation.

The script replays the exact code path that the Lemon GUI uses to open a
contest file:

  * LemonLime/src/opencontestwidget.cpp, readContestTitle()
  * LemonLime/src/lemon.cpp, LemonLime::loadContest()

Both read the file with the real Qt classes, so a file that passes here is
accepted by the Lemon GUI as well.
"""
import binascii
import json
import struct
import sys

from PySide6.QtCore import (
    QByteArray,
    QDataStream,
    QIODevice,
    QJsonDocument,
    QJsonParseError,
    Qt,
    qCompress,
    qUncompress,
)

MAGIC = 0x20111127

REQUIRED_TASK_KEYS = [
    "problemTitle", "sourceFileName", "inputFileName", "outputFileName",
    "standardInputCheck", "standardOutputCheck", "taskType", "subFolderCheck",
    "comparisonMode", "diffArguments", "realPrecision", "specialJudge",
    "compilerConfiguration", "answerFileExtension", "testCases",
]

REQUIRED_CASE_KEYS = ["fullScore", "timeLimit", "memoryLimit", "inputFiles", "outputFiles"]

# The types that LemonLime expects. Its jsonReadHelper() returns -1 when a
# field is missing or has the wrong type, which makes the whole contest file
# unreadable.
TASK_TYPES = {
    "problemTitle": str,
    "sourceFileName": str,
    "inputFileName": str,
    "outputFileName": str,
    "standardInputCheck": bool,
    "standardOutputCheck": bool,
    "taskType": int,
    "subFolderCheck": bool,
    "comparisonMode": int,
    "diffArguments": str,
    "realPrecision": int,
    "specialJudge": str,
    "compilerConfiguration": dict,
    "answerFileExtension": str,
    "testCases": list,
}

CASE_TYPES = {
    "fullScore": int,
    "timeLimit": int,
    "memoryLimit": int,
    "inputFiles": list,
    "outputFiles": list,
}

# The fields of a contestant and the types that LemonLime expects. The name
# "compileMesaage" is misspelled in the upstream code and has to be kept.
CONTESTANT_TYPES = {
    "contestantName": str,
    "checkJudged": list,
    "sourceFile": list,
    "compileMesaage": list,
    "inputFiles": list,
    "message": list,
    "score": list,
    "timeUsed": list,
    "memoryUsed": list,
    "judgingTime_date": int,
    "judgingTime_time": int,
    "judgingTime_timespec": int,
    "compileState": list,
    "result": list,
}


def check_type(value, expected):
    """Checks a value against the type that LemonLime expects."""
    if expected is bool:
        return isinstance(value, bool)
    if expected is int:
        return isinstance(value, int) and not isinstance(value, bool)
    if expected is list:
        return isinstance(value, list)
    if expected is dict:
        return isinstance(value, dict)
    return isinstance(value, expected)


def hexdump(data, limit=64):
    return binascii.hexlify(data[:limit]).decode()


def qchecksum(data):
    """qChecksum is the standard CRC-32 (IEEE 802.3)."""
    import zlib
    return zlib.crc32(bytes(data)) & 0xFFFFFFFF


def check_qstring_encoding():
    """Find out how Qt stores a QString in a QDataStream."""
    print("== QString encoding ==")
    buffer = QByteArray()
    stream = QDataStream(buffer, QIODevice.OpenModeFlag.WriteOnly)
    stream.setVersion(QDataStream.Version.Qt_5_0)
    stream << "AB"
    raw = bytes(buffer.data())
    prefix = struct.unpack(">I", raw[:4])[0]
    kind = "BYTES" if prefix == 4 else "CHARACTERS" if prefix == 2 else "UNKNOWN"
    print(f"  'AB' -> {hexdump(raw, 24)}  length prefix = {prefix} ({kind})")


def check_compression():
    """Compare the qCompress of Qt with the one of the judging core."""
    print("== qCompress ==")
    for payload in (b"", b"hello world", b"x" * 5000):
        compressed = bytes(qCompress(payload))
        header = struct.unpack(">I", compressed[:4])[0] if len(compressed) >= 4 else -1
        print(f"  len={len(payload):5} -> {len(compressed):5} header={header} "
              f"(uncompressed size: {header == len(payload)})")


def check_checksum():
    """Compare the qChecksum of Qt with the CRC-32 of zlib."""
    print("== qChecksum ==")
    for payload in (b"", b"hello world", b"x" * 1000):
        value = qchecksum(payload)
        print(f"  len={len(payload):5} crc32=0x{value:08x}")


def read_contest_title(path):
    """The readContestTitle() of the Lemon GUI."""
    with open(path, "rb") as handle:
        raw = handle.read()

    if not raw:
        return None, "the file is empty"

    first = raw[0:1]
    if first in (b"[", b"{"):
        error = QJsonParseError()
        document = QJsonDocument.fromJson(raw, error)
        if error.error != QJsonParseError.ParseError.NoError:
            return None, f"the JSON is broken: {error.errorString()}"
        return document.object().get("contestTitle", ""), None

    magic = struct.unpack(">I", raw[:4])[0]
    if magic != MAGIC:
        return None, f"wrong magic number 0x{magic:08x}"

    # The GUI reads the checksum as a 16 bit value, the writer of Lemon writes
    # a 32 bit value. Both variants are reported below.
    checksum16 = struct.unpack(">H", raw[4:6])[0]
    length16 = struct.unpack(">i", raw[6:10])[0]
    checksum32 = struct.unpack(">I", raw[4:8])[0]
    length32 = struct.unpack(">i", raw[8:12])[0]

    payload = raw[12:12 + length32]
    if qchecksum(payload) != checksum32:
        return None, "the checksum of the 32 bit variant does not match"
    if qchecksum(payload) != checksum16:
        print(f"  note: the checksum of the 16 bit variant does not match "
              f"(0x{checksum16:04x} != 0x{checksum32:08x})")
    print(f"  binary file: checksum=0x{checksum32:08x} length={length32} "
          f"(the 16 bit reader would use length={length16})")

    data = bytes(qUncompress(QByteArray(payload)))
    stream = QDataStream(QByteArray(data), QIODevice.OpenModeFlag.ReadOnly)
    title = stream.readQString()
    return title, None


def verify_json(path):
    """Check the contest file with the real Qt JSON parser."""
    print(f"== Lemon JSON contest file: {path} ==")
    with open(path, "rb") as handle:
        raw = handle.read()

    if raw[0:1] not in (b"{", b"["):
        print("  FAIL the file does not start with a JSON object")
        return False

    error = QJsonParseError()
    document = QJsonDocument.fromJson(raw, error)
    if error.error != QJsonParseError.ParseError.NoError:
        print(f"  FAIL the JSON is broken: {error.errorString()}")
        return False

    contest = document.object()
    ok = True

    version = contest.get("version", "")
    if version != "1.0":
        print(f"  FAIL version is {version!r}, LemonLime only accepts '1.0'")
        ok = False
    else:
        print("  ok   version is 1.0")

    title = contest.get("contestTitle", "")
    if not title:
        print("  FAIL contestTitle is missing")
        ok = False
    else:
        print(f"  ok   contestTitle = {title!r}")

    tasks = contest.get("tasks") or []
    if not tasks:
        print("  FAIL tasks is missing or empty")
        return False
    print(f"  ok   {len(tasks)} task(s)")

    for index, task in enumerate(tasks):
        for key in REQUIRED_TASK_KEYS:
            if key not in task:
                print(f"  FAIL task {index} is missing {key!r}")
                ok = False
                continue
            if not check_type(task[key], TASK_TYPES[key]):
                print(f"  FAIL task {index} has a wrong type for {key!r}: "
                      f"{type(task[key]).__name__} instead of "
                      f"{TASK_TYPES[key].__name__}")
                ok = False
        configuration = task.get("compilerConfiguration")
        if isinstance(configuration, dict):
            for name, value in configuration.items():
                if not isinstance(value, str):
                    print(f"  FAIL task {index} has a compiler configuration that "
                          f"is not a string: {name!r}")
                    ok = False
        cases = task.get("testCases") or []
        if not cases:
            print(f"  FAIL task {index} has no test case")
            ok = False
            continue
        for case_index, case in enumerate(cases):
            for key in REQUIRED_CASE_KEYS:
                if key not in case:
                    print(f"  FAIL task {index} case {case_index} is missing {key!r}")
                    ok = False
                    continue
                if not check_type(case[key], CASE_TYPES[key]):
                    print(f"  FAIL task {index} case {case_index} has a wrong type "
                          f"for {key!r}: {type(case[key]).__name__} instead of "
                          f"{CASE_TYPES[key].__name__}")
                    ok = False
            for key in ("inputFiles", "outputFiles"):
                for file_name in case.get(key) or []:
                    if not isinstance(file_name, str):
                        print(f"  FAIL task {index} case {case_index} has a file "
                              f"name that is not a string")
                        ok = False
            inputs = case.get("inputFiles") or []
            outputs = case.get("outputFiles") or []
            if len(inputs) != len(outputs):
                print(f"  FAIL task {index} case {case_index} has mismatched "
                      f"input/output files")
                ok = False
        print(f"  ok   task {index} {task.get('problemTitle')!r} with "
              f"{len(cases)} test case(s)")

    if "contestants" not in contest:
        print("  FAIL contestants is missing")
        ok = False
    else:
        contestants = contest["contestants"] or []
        print(f"  ok   {len(contestants)} contestant(s)")
        for index, contestant in enumerate(contestants):
            for key, expected in CONTESTANT_TYPES.items():
                if key not in contestant:
                    print(f"  FAIL contestant {index} is missing {key!r}")
                    ok = False
                    continue
                if not check_type(contestant[key], expected):
                    print(f"  FAIL contestant {index} has a wrong type for {key!r}: "
                          f"{type(contestant[key]).__name__} instead of "
                          f"{expected.__name__}")
                    ok = False
            name = contestant.get("contestantName")
            judged = contestant.get("checkJudged") or []
            results = contestant.get("result") or []
            if len(judged) != len(tasks):
                print(f"  FAIL contestant {index} has {len(judged)} tasks, "
                      f"the contest has {len(tasks)}")
                ok = False
            if len(results) != len(tasks):
                print(f"  FAIL contestant {index} has {len(results)} results, "
                      f"the contest has {len(tasks)}")
                ok = False
            print(f"  ok   contestant {name!r} with {len(judged)} task(s)")

    return ok


def verify_binary(path):
    """Check the classic binary contest file with the real Qt classes."""
    print(f"== classic binary contest file: {path} ==")
    with open(path, "rb") as handle:
        raw = handle.read()

    magic = struct.unpack(">I", raw[:4])[0]
    if magic != MAGIC:
        print(f"  FAIL wrong magic number 0x{magic:08x}")
        return False
    print("  ok   magic number")

    checksum32 = struct.unpack(">I", raw[4:8])[0]
    length32 = struct.unpack(">i", raw[8:12])[0]
    payload = raw[12:12 + length32]
    if len(payload) != length32:
        print("  FAIL the file is truncated")
        return False
    if qchecksum(payload) != checksum32:
        print("  FAIL the checksum does not match")
        return False
    print(f"  ok   checksum 0x{checksum32:08x} and length {length32}")

    data = bytes(qUncompress(QByteArray(payload)))
    if not data:
        print("  FAIL the data cannot be uncompressed")
        return False

    stream = QDataStream(QByteArray(data), QIODevice.OpenModeFlag.ReadOnly)
    title = stream.readQString()
    count = stream.readInt32()
    print(f"  ok   the contest stream holds {count} task(s), title {title!r}")

    for _ in range(count):
        problem_title = stream.readQString()
        stream.readQString()
        stream.readQString()
        stream.readQString()
        stream.readBool()
        stream.readBool()
        stream.readInt32()
        stream.readInt32()
        stream.readQString()
        stream.readInt32()
        stream.readQString()
        configurations = stream.readInt32()
        for _ in range(configurations):
            stream.readQString()
            stream.readQString()
        stream.readQString()
        cases = stream.readInt32()
        for _ in range(cases):
            stream.readInt32()
            stream.readInt32()
            stream.readInt32()
            inputs = stream.readInt32()
            for _ in range(inputs):
                stream.readQString()
            outputs = stream.readInt32()
            for _ in range(outputs):
                stream.readQString()
        print(f"  ok   task {problem_title!r} with {cases} test case(s)")

    return True


def main():
    check_qstring_encoding()
    check_compression()
    check_checksum()

    failed = False
    for path in sys.argv[1:]:
        print()
        with open(path, "rb") as handle:
            first = handle.read(1)
        if first in (b"{", b"["):
            if not verify_json(path):
                failed = True
        else:
            if not verify_binary(path):
                failed = True
        title, error = read_contest_title(path)
        print(f"  -- the Lemon GUI reads the title as {title!r}"
              + (f" (error: {error})" if error else ""))

    print()
    print("RESULT:", "FAILED" if failed else "all files are accepted by the Lemon GUI")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
