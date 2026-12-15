SKIPMOUNT=true
[ "$ARCH" = arm64 ] || abort "This prototype requires ARM64"
[ "$API" -eq 27 ] || abort "This prototype requires Android API 27"
set_perm "$MODPATH/bin/sogoupromise-agent" 0 0 0755
set_perm "$MODPATH/service.sh" 0 0 0755
