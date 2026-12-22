/src/jdkm download </dev/null | tee /tmp/l
n=$(grep -cE '^ +[0-9]+ +[0-9]' /tmp/l); r=0
export JAVA_HOME=/root/.local/share/jdkm/current PATH=/root/.local/share/jdkm/current/bin:$PATH
i=1; while [ $i -le $n ]; do
  if /src/jdkm download $i --dir /root/.local/share/jdkm/java/v$i >/tmp/o 2>&1; then
    d=/root/.local/share/jdkm/java/v$i; echo "OK $i $($d/bin/java -version 2>&1 | head -1) links=$(find $d -type l | wc -l) $(grep -E 'LIBC|OS_NAME' $d/release | tr '\n' ' ')"; rm -rf $d
  else r=1; echo "FALHOU $i"; tr '\r' '\n' </tmp/o | tail -5; fi
  i=$((i+1)); done; exit $r
