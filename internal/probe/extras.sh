# silicon-top extras: what mactop's stream leaves out. mactop reports only the
# top 20 processes by CPU and no addresses, so this lists every process and the
# IPv4 setup of each en* interface. Runs as the normal user via `sh -c`.
#
# Line protocol, one frame per pass, parsed by internal/mactop/extras.go:
#   P <pid> <cpu%> <mem%> <rss_kb> <command path>
#   D <default route interface>
#   N <interface> <ip|mask|gateway|dhcp|dns> <value>
#   E 1|0        end of frame; 1 when it carries network lines
#
# Usage: sh -c "$(cat extras.sh)" sh [seconds between passes]
PATH=$PATH:/usr/sbin:/sbin
LC_ALL=en_US.UTF-8
export PATH LC_ALL

network() {
  echo "D $(route -n get default 2>/dev/null | awk '/interface:/ {print $2}')"
  dns=$(scutil --dns 2>/dev/null)
  for i in $(ifconfig -lu); do
    case $i in en*) ;; *) continue ;; esac
    ip=$(ipconfig getifaddr "$i" 2>/dev/null) || continue
    [ -n "$ip" ] || continue
    echo "N $i ip $ip"
    echo "N $i mask $(ipconfig getoption "$i" subnet_mask 2>/dev/null)"
    echo "N $i gateway $(route -n get -ifscope "$i" default 2>/dev/null | awk '/gateway:/ {print $2}')"
    echo "N $i dhcp $(ipconfig getoption "$i" server_identifier 2>/dev/null)"
    # The scoped section lists the servers configured on each interface.
    printf '%s\n' "$dns" | awk -v want="($i)" -v name="$i" '
      /scoped queries/ {scoped=1}
      /^resolver/ {n=0}
      /nameserver\[/ {ns[n++]=$3}
      scoped && /if_index/ && $NF==want {for (k=0; k<n; k++) print "N", name, "dns", ns[k]; exit}'
  done
}

n=0
while :; do
  ps -axo pid=,pcpu=,pmem=,rss=,comm= 2>/dev/null | sed 's/^/P /'
  net=0
  if [ $((n % 5)) -eq 0 ]; then network; net=1; fi
  echo "E $net"
  n=$((n + 1))
  sleep "${1:-2}"
done
