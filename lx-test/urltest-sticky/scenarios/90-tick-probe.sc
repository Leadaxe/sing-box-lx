# Does the scheduled run of the group happen at all? interval 1m, one request, then 150 s of quiet.
nodes 3
interval 1m
sticky base_domain
row www.example.com ok ok ok
start
req www.example.com
note quiet for 150 s
pause 150
req www.example.com
grouplog
