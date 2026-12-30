#!/bin/sh
BAT_CAP="/sys/class/power_supply/qcom-battery/capacity"
BAT_TEMP="/sys/class/power_supply/qcom-battery/temp"
CHG_BEH="/sys/class/power_supply/pmi8998-charger/charge_behaviour"
[ -r "$BAT_CAP" ] && [ -w "$CHG_BEH" ] || exit 0

CAP=$(cat "$BAT_CAP" 2>/dev/null || echo 50)
TEMP=$(cat "$BAT_TEMP" 2>/dev/null || echo 300) # tenths of deg C (430 = 43.0C)
CUR=$(cat "$CHG_BEH" 2>/dev/null || echo "")

set_mode() {
  local want=$1 reason=$2
  case "$CUR" in
    *"[$want]"*) ;;
    *) echo "$want" > "$CHG_BEH" && logger -t mi8-charge-guard "$reason -> $want (cap=${CAP}% temp=${TEMP})" ;;
  esac
}

# 1. Low-battery failsafe: never let the server die
if [ "$CAP" -le 25 ]; then
  set_mode auto "Emergency low battery ${CAP}% <= 25%"
# 2. High battery temperature protection (prevent swelling during heavy load)
elif [ "$TEMP" -ge 430 ]; then
  set_mode inhibit-charge "Battery temp ${TEMP} >= 43.0C"
# 3. Normal 60%-80% hysteresis band
elif [ "$CAP" -ge 80 ]; then
  set_mode inhibit-charge "Battery ${CAP}% >= 80%"
elif [ "$CAP" -le 60 ] && [ "$TEMP" -le 400 ]; then
  set_mode auto "Battery ${CAP}% <= 60% and temp <= 40.0C"
fi
