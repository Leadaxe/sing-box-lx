# smoke: all names served everywhere
nodes 3
sticky domain
row www.example.com ok ok ok
row auth.example.com ok ok ok
row api.example.com ok ok ok
row dead.example.com ok ok ok
row other.test ok ok ok
start
req www.example.com 2
req auth.example.com 2
req api.example.com 2
req dead.example.com 2
req other.test 2
