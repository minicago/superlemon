# lemon-server

基于 **Project Lemon** 评测核心的在线评测（OJ）服务器。

* **`/submit`** —— 填写选手姓名、选择题目、粘贴代码。代码被写入比赛目录的
  `source/<选手名>/<题目>.cpp`，随后进入评测队列。
* **`/result`** —— 通过 SSE（Server-Sent Events）实时显示评测结果，评测一结束
  立刻推送，不需要刷新页面。
* **比赛文件即数据源** —— 服务器启动时读取一个 `.cdf` 文件生成比赛，每次评测
  结束后把结果写回同一个文件，因此 Lemon GUI 里看到的排名和服务器上的完全一致。

服务器不带图形界面，评测核心是 Lemon 的无头（headless）移植版，因此可以在
没有 X11 / Qt 的服务器上运行。

---

## 1. 快速开始

```powershell
# 编译评测核心
powershell -ExecutionPolicy Bypass -File scripts\build.ps1

# 用一个包含 cdf 的目录启动（目录里会找 *.cdf）
powershell -ExecutionPolicy Bypass -File scripts\start.ps1 E:\contests\mycontest

# 或者直接给出 cdf 文件
powershell -ExecutionPolicy Bypass -File scripts\start.ps1 E:\contests\mycontest\mycontest.cdf
```

启动后打开 `http://localhost:8080/`。

启动时服务器会打印它用的是哪个文件：

```
lemon-server is listening on http://0.0.0.0:8080
  contest: Lemon Demo Contest
  cdf:     E:\contests\mycontest\lemon-contest.cdf
  dir:     E:\contests\mycontest
  judge:   E:\superlemon\bin\lemon-judge.exe
```

目录约定与 Lemon GUI 完全一致，比赛目录里应该有：

```
mycontest/
├─ mycontest.cdf     比赛文件（任务、测试数据、评测结果）
├─ settings.json     可选，编译器与限制
├─ data/<题目>/      测试数据
├─ source/<选手名>/  选手代码（提交后写入这里）
└─ temp/             编译与运行产生的临时文件
```

---

### 安装版：一条命令开始比赛

发布版自带安装程序。**双击 `superlemon-<版本>-release.exe`** 就装好了：装到
`%LOCALAPPDATA%\Programs\superlemon`（只装给当前用户，不需要管理员权限），
并且把 `superlemon` 命令加入 PATH。

装好之后，在**任意一个目录**的命令行里：

```powershell
cd E:\contests\mycontest
superlemon
```

命令会读取该目录里的 Lemon 比赛文件（`*.cdf`）并启动服务器，接着打开
<http://localhost:8080/> 就能提交、看结果和排行榜。如果这个目录里还没有比赛
文件，命令会用发布版自带的模板**在当前目录新建一场比赛**（两道题，测试数据
齐全），然后照样启动服务器。

`superlemon` 的参数：

| 参数 | 说明 |
| --- | --- |
| `--dir DIRECTORY` | 用别的目录当比赛目录 |
| `--port PORT` | 换端口（默认 8080） |
| `--host HOST` | 换监听地址（默认 `0.0.0.0`） |
| `--password PASSWORD` | 打开比赛模式：看排行榜和结果要口令，提交照常 |
| `--no-sample` | 目录里没有比赛文件时不新建，直接报错 |
| `--version` | 打印版本 |
| `--help` | 打印帮助 |
## 2. 比赛文件

### 2.1 格式

LemonLime 0.3 及以后以 JSON 保存比赛，并且**根据文件首字节自动判断格式**
（`vendor/LemonLime/src/lemon.cpp`）；经典 Project Lemon 用 `qCompress` +
`QDataStream` 的二进制格式。两种格式都能读取：

| 文件 | 内容 | 说明 |
| --- | --- | --- |
| `*.cdf`（JSON 内容） | LemonLime 格式 | **推荐**。GUI 的「添加比赛」对话框只列出 `*.cdf`，所以文件名叫 `.cdf`、内容是 JSON，两者结合即可直接被 Lemon 打开 |
| `*.cdf`（二进制内容） | 经典 Lemon 格式 | 能读，但**不能写回结果**（见 2.4） |
| `*.json` | LemonLime 格式 | 同样能读能写回 |

写回结果时使用 JSON 格式。

### 2.2 文件里有什么

```jsonc
{
  "version": "1.0",
  "contestTitle": "Lemon Demo Contest",
  "tasks": [
    {
      "problemTitle": "A + B",
      "sourceFileName": "A",              // 源文件名与题目标识
      "inputFileName": "A.in",
      "outputFileName": "A.out",
      "taskType": 0,                      // 0 traditional, 1 answers-only
      "comparisonMode": 0,                // 0 逐行, 1 忽略空白, 2 外部工具, 3 浮点数, 4 特殊评测
      "realPrecision": 6,
      "answerFileExtension": "out",
      "compilerConfiguration": { "g++": "default" },
      "testCases": [
        {
          "fullScore": 100,
          "timeLimit": 1000,
          "memoryLimit": 128,
          "inputFiles": ["A/1.in", "A/2.in"],   // 相对于 data/
          "outputFiles": ["A/1.out", "A/2.out"]
        }
      ]
    }
  ],
  "contestants": [ /* 评测结果，见 2.3 */ ]
}
```

`sourceFileName` 同时是题目标识：提交的代码被写到
`source/<选手名>/<sourceFileName>.cpp`，评测时也从这里取。

### 2.3 写回的结果

每次评测结束后，服务器把结果写回 `contestants` 数组。结构与 Lemon 的
`Contestant` 类完全一致（`vendor/LemonLime/src/core/contestant.cpp`）：

```jsonc
{
  "contestantName": "alice",
  "checkJudged":  [true, false],        // 每个题目一个
  "compileState": [0, 1],              // 0 编译成功, 1 没有源文件, 2 编译错误 ...
  "sourceFile":  ["A.cpp", ""],
  "compileMesaage": ["", ""],          // 注意：上游就是这个拼写，不能改
  "inputFiles":  [[["1.in", "2.in"]], []],   // 题目 -> 测试点 -> 数据文件
  "result":      [[[0, 0]], []],             // 题目 -> 测试点 -> 判定枚举值
  "message":     [[["", ""]], []],
  "score":       [[[100, 100]], []],
  "timeUsed":    [[[0, 15]], []],
  "memoryUsed":  [[[4684, 4688]], []],
  "judgingTime_date": 2461402,         // QDate::toJulianDay()
  "judgingTime_time": 6984241,         // 毫秒数，当天的 00:00 起算
  "judgingTime_timespec": 0            // 0 本地时间, 1 UTC
}
```

判定值是 Lemon 的 `ResultState`：`0` CorrectAnswer、`1` WrongAnswer、
`2` PartlyCorrect、`3` TimeLimitExceeded、`4` MemoryLimitExceeded、
`5` CannotStartProgram、`6` FileError、`7` RunTimeError、
`8` InvalidSpecialJudge、`9` SpecialJudgeTimeLimitExceeded`、
`10` SpecialJudgeRunTimeError、`11` Skipped。

选手来自 `source/` 目录：每个子目录都是一个选手，和 Lemon 的
`Contest::refreshContestantList()` 一样。服务器在写回结果时会把新出现的选手
补进 `contestants` 数组。

### 2.4 关于经典二进制格式

经典 Lemon 写校验和用 32 位整数，读回来却按 16 位读
（`vendor/Lemon/lemon.cpp`、`vendor/LemonLime/src/lemon.cpp`），后面的字段因此
全部错位。这是上游本身的问题。为了不复制这个缺陷，**写回结果只支持 JSON
格式**；二进制格式可以读取，但不能写回。

---

## 3. 设置文件 `settings.json`

编译器和一些限制不属于比赛文件，因为 Lemon 把它们放在用户设置里而不是比赛
里。服务器用同样的做法：`settings.json` 放在比赛文件旁边，服务器会自动找到它。

```jsonc
{
  "compileTimeLimit": 10000,        // 编译时间上限（毫秒）
  "specialJudgeTimeLimit": 5000,    // 特殊评测器时间上限（毫秒）
  "fileSizeLimit": 50,              // 提交代码大小上限（KB）
  "numberOfThreads": 1,             // 同时评测的题目数
  "compilers": [
    {
      "name": "g++",
      "type": "typical",            // typical | interpretive
      "location": "g++",            // 编译器命令或绝对路径
      "sourceExtensions": ["cpp", "cc", "cxx"],
      "configurations": {
        "default": { "arguments": "-o %s %s.* -O2" }
      },
      "timeLimitRatio": 1,           // 时间上限倍率
      "memoryLimitRatio": 1          // 内存上限倍率
    }
  ]
}
```

这个文件是可选的，不存在时使用内置默认值（`g++`，`-o %s %s.* -O2`）。
也可以用 `LEMON_SERVER_CONFIG` 指定其它路径。

### 3.1 比赛模式（口令）

比赛进行时，排行榜和评测结果不应该被提前看到。打开**比赛模式**之后，`/board`
和 `/result` 页面（以及它们背后的接口）都需要口令才能查看；提交页面始终开放，
选手照常提交代码、排队评测。

口令是命令 `superlemon` 的参数：

```powershell
cd E:\contests\mycontest
superlemon --password olympiad
```

这样启动的比赛就是**比赛模式**：只有看排行榜（`/board`）和结果（`/result`）
要口令，首页和提交页面照常使用。命令行的参数也可以写成 `--password=olympiad`。

口令不想出现在命令行里（进程列表里能看到参数），就写进比赛文件旁边的
`settings.json`，或者用环境变量：

```jsonc
{
  "contestMode": true,            // 打开比赛模式
  "contestPassword": "olympiad",  // 口令
  "contestSessionHours": 12       // 一次解锁能看多久（小时，默认 12）
}
```

| 变量 | 说明 |
| --- | --- |
| `LEMON_SERVER_CONTEST_MODE` | `1`/`true` 打开比赛模式，`0`/`false` 关闭 |
| `LEMON_SERVER_PASSWORD` | 口令 |
| `LEMON_SERVER_SESSION_HOURS` | 一次解锁的有效时间（小时） |

命令行参数 > 环境变量 > `settings.json`，后者最省事：比赛期间一直有效，
不用每次都记口令。打开比赛模式却没有口令时，服务器会拒绝启动并给出提示，
避免结果被公开。

口令的用法：

- 打开 `/board` 或 `/result` 会跳到 `/unlock`，输入口令后回到原来想看的页面；
- 口令不出现在网址里：服务器给浏览器发一个签名的 Cookie（`HttpOnly`），
  有效期由 `contestSessionHours` 决定；
- 首页上的 **Lock this browser** 可以立刻把当前浏览器重新锁上；
- 只有排行榜和结果要口令：`/`、`/submit`、`/api/problems` 始终开放，
  比赛文件（`.cdf`）也照常写回结果，所以 Lemon GUI 里看到的始终是完整成绩；
- 排行榜和结果的数据接口（`/api/board`、`/api/board.html`、`/api/state`、
  `/api/events`、`/api/submissions/<id>`）跟页面一起保护：页面靠这些接口
  取数据，只锁页面的话，直接请求 JSON 就能绕过口令看到成绩。

---

## 4. 架构

```
                        浏览器
                          │  HTTP + SSE
                 ┌────────▼────────┐
                 │  server/         │  Node.js（零依赖）
                 │  ├ server.js     │  路由 + SSE 推送
                 │  ├ lib/config    │  解析启动路径，定位比赛文件
                 │  ├ lib/contest   │  通过评测核心读取比赛
                 │  ├ lib/store     │  提交与结果持久化
                 │  ├ lib/queue     │  单线程评测队列
                 │  └ lib/judge     │  调用评测核心（带 --write-back）
                 └────────┬────────┘
                          │  fork/exec
                 ┌────────▼────────┐
                 │  judge/          │  Go（无第三方依赖）
                 │  ├ contestfile.go│  读取 cdf / json 比赛文件
                 │  ├ results.go    │  把结果写回比赛文件
                 │  ├ judge.go      │  编译 + 逐测试点运行 + 统计
                 │  ├ compare.go    │  输出比较（移植自 Lemon）
                 │  ├ runner*.go    │  进程、超时与内存限制
                 │  └ lemonjson.go  │  写出 LemonLime 格式
                 └────────┬────────┘
                          │
                 ┌────────▼────────┐
                 │  比赛目录          │  可直接用 Lemon 打开
                 │  ├ *.cdf          │  比赛文件（任务 + 结果）
                 │  ├ settings.json  │  编译器与限制
                 │  ├ data/<题目>/   │  测试数据
                 │  ├ source/<选手>/ │  选手代码
                 │  └ temp/          │  临时文件
                 └─────────────────┘
```

评测流程与 Lemon 一致：

1. 在 `source/<选手名>/` 里找到题目的源文件（`<题目>.cpp`）。
2. 用 `settings.json` 里的编译器命令编译，产物为 `<题目>.exe`（Windows）
   或 `<题目>`（Unix）。
3. 对每个测试点运行程序，把标准输入喂进去，比较程序输出与标准输出。
4. 按测试点得分汇总出总分与最终判定。
5. **把结果写回比赛文件**，格式与 Lemon 的 `Contestant` 一致。

队列与提交记录保存在比赛目录的 `.lemon-server/` 中，所以服务器重启不会丢东西：
重启时处于 `judging` 状态的提交会重新进入队列并再次评测，结果同样写回比赛文件。

---

## 5. 与 Lemon 源码的关系

`judge/` 目录是 **Project Lemon 评测逻辑的无头移植版**，直接对照上游源码编写：

| lemon-server | 上游文件 | 内容 |
| --- | --- | --- |
| `judge/compare.go` | `vendor/Lemon/judgingthread.cpp` | 输出比较的五种模式 |
| `judge/judge.go` | `vendor/Lemon/assignmentthread.cpp`、`judgingthread.cpp` | 源文件查找、编译、逐点评测 |
| `judge/result.go` | `vendor/Lemon/globaltype.h` | `CompileState` / `ResultState` 枚举值 |
| `judge/model.go` | `vendor/Lemon/contest.h`、`task.h`、`testcase.h`、`compiler.h` | 比赛、题目、测试点、编译器的数据模型 |
| `judge/contestfile.go` | `vendor/LemonLime/src/lemon.cpp`、`src/core/contest.cpp` | 读取比赛文件 |
| `judge/results.go` | `vendor/LemonLime/src/core/contestant.cpp` | 写回评测结果 |
| `judge/board.go` | `vendor/LemonLime/src/core/contestant.cpp` | 排行榜：分数、名次与每个评测点的结果 |
| `judge/boardhtml.go` | `vendor/LemonLime/src/component/exportutil/exportutil.cpp` | 把排行榜渲染成 Lemon 导出的成绩单 |
| `judge/lemonstyle.go` | `vendor/LemonLime/src/base/settings.cpp` | 判定文字、判定配色、排名配色方案 |
| `judge/lemonjson.go` | `vendor/LemonLime/src/core/contest.cpp` | 写出比赛文件 |
| `judge/cdf.go` | `vendor/Lemon/lemon.cpp` | 经典二进制格式 |

`CompileState` 与 `ResultState` 的**枚举值与上游逐一对应**，因此这里产生的判定
和 Lemon GUI 显示的判定可以互换。

### 许可证

Lemon 与 LemonLime 均为 **GPL-3.0-or-later**。本项目移植了它们的评测逻辑，
因此同样以 **GPL-3.0-or-later** 发布，并保留上游的版权声明：

* Project Lemon —— Zhipeng Jia、Menci 及贡献者
* Project LemonLime —— Zhipeng Jia、Dust1404 及贡献者

上游完整副本位于 `vendor/`，其许可证文件一并保留（`vendor/LemonLime/LICENSE`）。

---

## 6. 构建与运行

### 依赖

* Go 1.20+（编译评测核心）
* Node.js 18+（运行服务器，无 npm 依赖）
* 一个 C++ 编译器（默认 `g++`，路径可在 `settings.json` 中配置）

### 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `LEMON_SERVER_HOST` | `0.0.0.0` | 监听地址 |
| `LEMON_SERVER_PORT` | `8080` | 监听端口 |
| `LEMON_SERVER_CONTEST` | `./contest` | 比赛目录或比赛文件（命令行参数优先） |
| `LEMON_SERVER_CONFIG` | 比赛文件旁的 `settings.json` | 编译器与限制 |
| `LEMON_SERVER_JUDGE` | `./bin/lemon-judge.exe` | 评测核心可执行文件 |
| `LEMON_SERVER_CONTEST_MODE` | 关 | 打开比赛模式（`1`/`true`） |
| `LEMON_SERVER_PASSWORD` | 空 | 比赛模式的口令 |
| `LEMON_SERVER_SESSION_HOURS` | `12` | 一次解锁的有效时间（小时） |

---

## 7. HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/` | 首页，列出题目与比赛文件路径 |
| GET | `/submit` | 提交页面 |
| GET | `/result` | 实时结果页面 |
| GET | `/board` | 排行榜页面，做成 Lemon 导出的成绩单的样子，含每个评测点的详情 |
| POST | `/submit` | 提交代码。表单字段 `name`、`problem`、`code`；也接受 JSON |
| GET | `/api/problems` | 题目列表（JSON） |
| GET | `/api/contest` | 比赛文件路径与题目列表（JSON） |
| GET | `/api/state` | 当前全部状态快照（JSON） |
| GET | `/api/events` | SSE 事件流，事件名 `state` |
| GET | `/api/board` | 排行榜数据（JSON），含每道题、每个评测点的结果 |
| GET | `/api/board.html` | 排行榜 HTML，格式与 Lemon 导出的成绩单一致 |
| GET | `/api/submissions/<id>` | 单次提交的详情与源码 |
| GET | `/unlock` | 输入口令的页面，参数 `next` 指定解锁后回到哪个页面 |
| POST | `/unlock` | 校验口令，字段 `password`（可选 `next`）；成功返回 `303` 并下发 Cookie |
| POST | `/lock` | 立刻把当前浏览器重新锁上 |

提交成功时返回 `303` 并跳转到 `/result?submitted=<id>`；以 JSON 提交时返回 `202`
与提交记录。

比赛模式打开时，`/board`、`/result`、`/api/state`、`/api/events`、`/api/board`、
`/api/board.html`、`/api/submissions/<id>` 都要口令：网页跳到 `/unlock`，
接口返回 `401` 与 `{"locked": true}`。

---

## 8. 命令行

评测核心 `bin/lemon-judge` 也可以单独使用：

```powershell
# 读取比赛文件里的题目
bin\lemon-judge.exe problems --contest-file mycontest\mycontest.cdf

# 评测一次，并把结果写回比赛文件
bin\lemon-judge.exe judge --contest-file mycontest\mycontest.cdf `
    --contestant alice --problem A --write-back

# 从一个定义文件生成比赛文件（比赛文件已存在时需要 --force）
bin\lemon-judge.exe export --contest mycontest --force

# 经典二进制格式
bin\lemon-judge.exe export --contest mycontest --format binary --force

# 排行榜（JSON），含每个评测点的结果
bin\lemon-judge.exe board --contest-file mycontest\mycontest.cdf

# 排行榜（HTML），与 Lemon 导出的成绩单格式一致
bin\lemon-judge.exe board-html --contest-file mycontest\mycontest.cdf --out result.html

# 把没有提交的题目记成 0 分
bin\lemon-judge.exe normalize --contest-file mycontest\mycontest.cdf
```

# 从比赛文件中移除选手（例如清理测试选手）
bin\lemon-judge.exe remove-contestant --contest-file mycontest\mycontest.cdf --name alice,bob

`--contest-file` 读比赛文件，`--config` 指定 `settings.json`；不写
`--config` 时会自动在比赛文件旁边找 `settings.json`。老的 `--contest DIR`
（读 `contest.json`）仍然可用。

---

## 8.1 排行榜页面 `/board`

`/board` 页面**照搬 Lemon GUI 导出成绩单的排版**
（`vendor/LemonLime/src/component/exportutil/exportutil.cpp` 的
`writeHtml()` 与 `getContestantHtmlCode()`）：

- 上面是排名表：`Rank` / `Name` / `Total Score` / 每道题一列，分数单元格的
  底色由 Lemon 的配色方案算出来；点名字或分数可以跳到下面的详情。
- 下面是每位选手的详情：每道题一张表，逐个评测点列出
  `Test Case` / `Input File` / `Result` / `Time Used` / `Memory Used` /
  `Score`，判定、得分、耗时、内存与 Lemon 的导出一致。
- 编译未通过的题目显示 Lemon 的原文（`Cannot find valid source file`、
  `Compile error` …），编译错误信息也会原样带上去。
- 没评测的题目显示 `Not judged`。

排名的规则与 Lemon 一致：先按总分从高到低，同分同名次；总分相同时按名字
排序。Lemon 的 `Contestant::getTotalScore()` 在有未评测的题目时返回 `-1`，
页面上显示为 `Invalid`。

**没有提交的题目记 0 分。** Lemon 会把未评测的题目算成 `-1` 分（不可用），
这里不这样做：服务器在启动时（以及每次评测之后）会把选手**没有提交**的题目
写进比赛文件，`checkJudged` 置为 `true`、`compileState` 置为
`NoValidSourceFile`，这样 Lemon 的 `getTaskScore()` 返回 0 分而不是 `-1`，
排行榜和 GUI 里看到的总分也就一致了。已提交但还在排队的题目保持未评测状态。

---

## 9. 目录结构

```
superlemon/
├─ judge/            Go 评测核心
├─ server/           Node.js 服务器
│  └─ public/        前端页面
├─ contest/          示例比赛
│  ├─ lemon-contest.cdf  比赛文件（任务 + 评测结果）
│  ├─ settings.json      编译器与限制
│  ├─ contest.json       定义文件，用于生成比赛文件
│  ├─ data/              测试数据
│  ├─ source/            选手代码
│  └─ temp/              临时文件
├─ scripts/          构建、启动与验证脚本
├─ launcher/         `superlemon` 命令的启动脚本（Windows 与 Unix）
├─ tools/installer/  发布包的安装程序（Go，自解压）
├─ bin/              编译产物与服务日志
└─ vendor/           上游源码（GPL-3.0）
```

`contest/source/` 的目录结构与 Lemon 完全一致，Lemon GUI 打开同一场比赛时能
直接看到这些选手、他们的代码和评测结果。

---

## 10. 验证

```powershell
# 端到端冒烟测试：提交 -> 写入 source -> 排队 -> 评测 -> 写回比赛文件 -> SSE 推送
node scripts\smoke-test.js

# 比赛模式（口令）的端到端测试：锁定 -> 解锁 -> 重新锁定
node scripts\contest-mode-test.js

# Go 单元测试与静态检查
cd judge
go test ./...
go vet ./...

# 安装程序的单元测试
cd tools\installer
go test ./...
go vet ./...

# 用真实的 Qt 实现校验比赛文件
python scripts\verify-qt.py contest\lemon-contest.cdf
```

`verify-qt.py` 使用真实的 Qt 类（PySide6）重放 Lemon GUI 的读取路径
（`readContestTitle()` 与 `Contest::readFromJson()`），逐字段校验类型，用来
确认写回结果之后的文件仍然能被 Lemon 读取。

---

## 11. 发布包

### 11.1 生成发布包

```powershell
# 生成 dist\superlemon-<版本>-release.exe（双击即可安装）与便携版 zip
powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1

# 顺便跑一遍单元测试
powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Test

# 不打包 Node.js 运行时（目标机器需要自己装 Node.js 18+）
powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -NoNode
```

产物：

| 文件 | 说明 |
| --- | --- |
| `dist/superlemon-<版本>-release.exe` | 安装程序，双击即可安装 |
| `dist/superlemon-<版本>-portable.zip` | 同样的文件，解压后直接用 |
| `dist/superlemon-<版本>-release.exe.sha256` | 校验和 |

安装程序是一个**自解压**的可执行文件。`tools/installer` 里的 Go 程序把发布
用的文件打成一个 zip，追加到自己的副本后面；双击时它把文件解压到安装目录，
并把自己复制成 `remove.exe`——那是"程序和功能"里那条记录所调用的卸载程序。

> **文件名的讲究**：Windows 看到文件名里带 `setup`、`install` 或 `update`
> 的可执行文件，就当成"安装程序"，会要求管理员权限，即使程序根本不需要。
> 所以安装程序叫 `superlemon-<版本>-release.exe`，卸载程序叫 `remove.exe`。

### 11.2 安装程序做了什么

* 把文件解压到 `%LOCALAPPDATA%\Programs\superlemon`（`--dir` 可以换目录）。
* 把 `<安装目录>\bin` 加进当前用户的 PATH（`HKCU\Environment`），并广播
  `WM_SETTINGCHANGE`，新开的命令行就找得到 `superlemon`。
* 在开始菜单里放一个 `superlemon` 快捷方式，指向安装目录里的示例比赛。
* 在"程序和功能"里登记一条 `superlemon` 的记录，卸载命令指向 `remove.exe`。
* 把示例比赛复制到 `<安装目录>\contest`。

命令行参数：

| 参数 | 说明 |
| --- | --- |
| `--dir DIRECTORY` | 装到别的目录 |
| `--uninstall` | 卸载 |
| `--extract DIRECTORY` | 只解压，不安装 |
| `--no-path` | 不改 PATH |
| `--no-shortcut` | 不建开始菜单快捷方式 |
| `--no-uninstall-entry` | 不在"程序和功能"里登记 |
| `--silent` | 结束后不等待回车 |

### 11.3 卸载

在"程序和功能"里点卸载，或者：

```powershell
& "$env:LOCALAPPDATA\Programs\superlemon\remove.exe" --uninstall
```

卸载会移除 PATH 里的那一项、开始菜单的快捷方式和注册表里的记录，然后删掉
安装目录。安装程序自己还在运行，所以删除交给一个后台命令稍后完成。
