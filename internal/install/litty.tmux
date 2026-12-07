run-shell -b '@LITTY@ daemon >/dev/null 2>&1; true'
bind-key a switch-client -T litty
bind-key -T litty p run-shell -b "tmux display-popup -c '#{client_name}' -E -w 80% -h 80% -e 'LITTY_CLIENT=#{client_name}' '@LITTY@ programs'"
bind-key -T litty s run-shell -b '@LITTY@ pause >/dev/null 2>&1; true'
bind-key -T litty r run-shell -b '@LITTY@ resume >/dev/null 2>&1; true'
