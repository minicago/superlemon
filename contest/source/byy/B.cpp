#include<iostream>
using namespace std;

int main(){
    int a,b=0;
    while(a) b+=a%10,a/=10;
    cout<<b<<endl;
}