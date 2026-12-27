#!/bin/sh
# silicon-top Intel fallback probe.
#
# mactop refuses to run on Intel Macs, so silicon-top ships this POSIX shell
# probe and executes it (locally or over ssh) when the host is x86_64. It emits
# the same NDJSON shape as `mactop --headless --format json`, populating only
# what Intel macOS can provide without IOReport:
#
#   timestamp, cpu_usage, core_usages (per-core via `top` is unavailable on
#   Intel without root, so the aggregate is repeated per core and the sample
#   is flagged by the empty soc_metrics), memory, net_disk, processes,
#   thermal_state, system_info, power_supply, battery.
#
# With SILICON_TOP_SUDO=1 and passwordless sudo, `powermetrics` adds
# soc_metrics.cpu_power / total_power, cpu_temp and fans.
#
# Usage: intel.sh [interval_ms]
set -u
INTERVAL_MS=${1:-1000}
INTERVAL_S=$(awk "BEGIN{printf \"%.3f\", $INTERVAL_MS/1000}")
USE_SUDO=${SILICON_TOP_SUDO:-0}

NCPU=$(sysctl -n hw.ncpu 2>/dev/null || echo 1)
BRAND=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo "Intel")
MEMTOTAL=$(sysctl -n hw.memsize 2>/dev/null || echo 0)
PAGESIZE=$(sysctl -n hw.pagesize 2>/dev/null || echo 4096)

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

# --- one-shot samplers -------------------------------------------------------

net_counters() {
  # bytes in, bytes out summed over physical interfaces (en*)
  netstat -ibn 2>/dev/null | awk '$1 ~ /^en[0-9]+$/ && $3 ~ /Link/ {in+=$7; out+=$10} END {printf "%d %d\n", in, out}'
}

disk_counters() {
  # KB read, KB written on disk0 via iostat totals (cumulative since boot not
  # available; iostat -I gives totals)
  iostat -I -d disk0 2>/dev/null | awk 'NR==3 {printf "%.0f %.0f\n", $1*$2, 0}'
}

thermal_state() {
  lvl=$(sysctl -n machdep.xcpm.cpu_thermal_level 2>/dev/null || echo 0)
  case "$lvl" in
    0) echo Nominal ;;
    1|2|3|4|5|6|7|8|9|10) echo Fair ;;
    *) echo Serious ;;
  esac
}

memory_json() {
  vm=$(vm_stat 2>/dev/null)
  free=$(printf '%s' "$vm" | awk '/Pages free/ {gsub("\\.","",$3); print $3}')
  active=$(printf '%s' "$vm" | awk '/Pages active/ {gsub("\\.","",$3); print $3}')
  wired=$(printf '%s' "$vm" | awk '/Pages wired/ {gsub("\\.","",$4); print $4}')
  compressed=$(printf '%s' "$vm" | awk '/occupied by compressor/ {gsub("\\.","",$5); print $5}')
  spec=$(printf '%s' "$vm" | awk '/Pages speculative/ {gsub("\\.","",$3); print $3}')
  used=$(( (${active:-0} + ${wired:-0} + ${compressed:-0}) * PAGESIZE ))
  avail=$(( MEMTOTAL - used ))
  swap=$(sysctl -n vm.swapusage 2>/dev/null)
  swap_total=$(printf '%s' "$swap" | awk '{gsub("M","",$3); printf "%d", $3*1048576}')
  swap_used=$(printf '%s' "$swap" | awk '{gsub("M","",$6); printf "%d", $6*1048576}')
  pct=$(awk "BEGIN{printf \"%.2f\", ($used/$MEMTOTAL)*100}")
  lvl=$(sysctl -n kern.memorystatus_vm_pressure_level 2>/dev/null || echo 1)
  case "$lvl" in 2) st=Warning ;; 4) st=Critical ;; *) st=Normal; lvl=1 ;; esac
  printf '{"total":%s,"used":%s,"available":%s,"swap_total":%s,"swap_used":%s,"compressed":%s,"pressure_level":%s,"pressure_state":"%s","pressure_approx":%s}' \
    "$MEMTOTAL" "$used" "$avail" "${swap_total:-0}" "${swap_used:-0}" "$(( ${compressed:-0} * PAGESIZE ))" "$lvl" "$st" "$pct"
}

processes_json() {
  # top -l 2 so cpu% is a real delta; take the second sample's process rows.
  top -l 2 -n 15 -o cpu -stats pid,command,cpu,mem -s "$(awk "BEGIN{printf \"%d\", ($INTERVAL_S<1)?1:$INTERVAL_S}")" 2>/dev/null \
    | awk -v total="$MEMTOTAL" '
      /^PID/ {hdr++; next}
      hdr==2 && $1 ~ /^[0-9]+$/ {
        pid=$1; cpu=$(NF-1); mem=$NF;
        cmd=""; for(i=2;i<=NF-2;i++) cmd=cmd (i>2?" ":"") $i;
        gsub(/\\/,"\\\\",cmd); gsub(/"/,"\\\"",cmd);
        kb=mem; unit=substr(mem,length(mem));
        sub(/[KMG]\+?$/,"",kb);
        if(unit=="M") kb=kb*1024; else if(unit=="G") kb=kb*1048576;
        mp = total>0 ? (kb*1024/total)*100 : 0;
        printf "%s{\"pid\":%d,\"command\":\"%s\",\"cpu_percent\":%s,\"gpu_ms_per_sec\":0,\"memory_percent\":%.4f,\"rss_kb\":%d}", (n++?",":""), pid, cmd, cpu, mp, kb
      }'
}

cpu_usage() {
  # second sample of top's aggregate line: "CPU usage: 3.57% user, 7.14% sys, 89.28% idle"
  top -l 2 -n 0 -s 1 2>/dev/null | awk '/^CPU usage/ {u=$3; s=$5} END {gsub("%","",u); gsub("%","",s); printf "%.2f\n", u+s}'
}

power_json() {
  batt=$(pmset -g batt 2>/dev/null)
  src=$(printf '%s' "$batt" | awk -F"'" '/Now drawing/ {print $2}')
  case "$src" in "AC Power") ac=true ;; *) ac=false ;; esac
  printf '"power_supply":{"on_ac_power":%s,"adapter_connected":%s,"adapter_watts":0,"source":"%s"}' "$ac" "$ac" "$(json_escape "${src:-Unknown}")"
  pct=$(printf '%s' "$batt" | awk -F'\t' '/InternalBattery/ {split($2,a,";"); gsub("%","",a[1]); gsub(" ","",a[1]); print a[1]}')
  if [ -n "$pct" ]; then
    state=$(printf '%s' "$batt" | awk -F';' '/InternalBattery/ {gsub(" ","",$2); print $2}')
    charging=false; [ "$state" = "charging" ] && charging=true
    printf ',"battery":{"present":true,"percent":%s,"charging":%s,"on_ac_power":%s,"state":"%s","power_watts":0}' "$pct" "$charging" "$ac" "$(json_escape "$state")"
  fi
}

powermetrics_json() {
  # Only with sudo. Emits cpu_power / total_power / cpu_temp / fans fragments.
  [ "$USE_SUDO" = "1" ] || return 0
  pm=$(sudo -n powermetrics -n 1 -i 500 --samplers cpu_power,smc 2>/dev/null) || return 0
  cpuw=$(printf '%s' "$pm" | awk '/CPU Power/ {print $3/1000}')
  pkgw=$(printf '%s' "$pm" | awk '/Package Power/ {print $3/1000}')
  temp=$(printf '%s' "$pm" | awk '/CPU die temperature/ {print $4}')
  fan=$(printf '%s' "$pm" | awk '/^Fan:/ {print $2}')
  printf '%s|%s|%s|%s' "${cpuw:-0}" "${pkgw:-0}" "${temp:-0}" "${fan:-}"
}

# --- main loop ---------------------------------------------------------------

prev_net=$(net_counters); prev_t=$(date +%s)
while :; do
  sleep "$INTERVAL_S"
  now_t=$(date +%s); dt=$(( now_t - prev_t )); [ "$dt" -lt 1 ] && dt=1
  cur_net=$(net_counters)
  in_rate=$(awk -v a="${prev_net% *}" -v b="${cur_net% *}" -v dt="$dt" 'BEGIN{printf "%.2f", (b-a)/dt}')
  out_rate=$(awk -v a="${prev_net#* }" -v b="${cur_net#* }" -v dt="$dt" 'BEGIN{printf "%.2f", (b-a)/dt}')
  prev_net=$cur_net; prev_t=$now_t

  usage=$(cpu_usage); [ -z "$usage" ] && usage=0
  cores=""
  i=0
  while [ "$i" -lt "$NCPU" ]; do cores="$cores${cores:+,}$usage"; i=$((i+1)); done

  pm=$(powermetrics_json)
  cpuw=${pm%%|*}; rest=${pm#*|}; pkgw=${rest%%|*}; rest=${rest#*|}; temp=${rest%%|*}; fanrpm=${rest#*|}
  fans='[]'
  [ -n "$fanrpm" ] && fans="[{\"id\":0,\"name\":\"Fan 0\",\"rpm\":${fanrpm%.*},\"target_rpm\":0,\"min_rpm\":0,\"max_rpm\":0,\"mode\":\"auto\",\"tach_readable\":true}]"

  ts=$(date +%Y-%m-%dT%H:%M:%S%z | sed 's/\([0-9][0-9]\)$/:\1/')
  printf '{"timestamp":"%s","soc_metrics":{"cpu_power":%s,"gpu_power":0,"ane_power":0,"dram_power":0,"gpu_sram_power":0,"system_power":0,"total_power":%s,"gpu_freq_mhz":0,"gpu_active":0,"e_cluster_active":0,"p_cluster_active":0,"e_cluster_freq_mhz":0,"p_cluster_freq_mhz":0,"soc_temp":%s,"cpu_temp":%s,"gpu_temp":0,"dram_read_bw_gbs":0,"dram_write_bw_gbs":0,"dram_bw_combined_gbs":0,"ane_read_bw_gbs":0,"ane_write_bw_gbs":0,"ane_bw_combined_gbs":0,"ane_active":0},' \
    "$ts" "${cpuw:-0}" "${pkgw:-0}" "${temp:-0}" "${temp:-0}"
  printf '"memory":%s,' "$(memory_json)"
  printf '"net_disk":{"out_packets_per_sec":0,"out_bytes_per_sec":%s,"in_packets_per_sec":0,"in_bytes_per_sec":%s,"read_ops_per_sec":0,"write_ops_per_sec":0,"read_kbytes_per_sec":0,"write_kbytes_per_sec":0},' "$out_rate" "$in_rate"
  printf '"cpu_usage":%s,"pcpu_usage":[0,%s],"gpu_usage":0,"gpu_metrics":{"freq_mhz":0,"active_percent":0},"tflops_fp32":0,"tflops_fp16":0,' "$usage" "$usage"
  printf '"core_usages":[%s],' "$cores"
  printf '"system_info":{"name":"%s","core_count":%s,"p_core_count":%s,"gpu_core_count":0},' "$(json_escape "$BRAND")" "$NCPU" "$NCPU"
  printf '"thermal_state":"%s",' "$(thermal_state)"
  printf '"processes":[%s],' "$(processes_json)"
  printf '"network_links":{},"thunderbolt_info":null,"tb_net_total_bytes_in_per_sec":0,"tb_net_total_bytes_out_per_sec":0,"rdma_status":{"available":false,"status":"n/a"},'
  printf '"fans":%s,' "$fans"
  printf '%s' "$(power_json)"
  printf ',"silicon_top_probe":"intel"}\n'
done
