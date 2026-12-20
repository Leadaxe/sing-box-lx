# Check 3 on the current core: while one name is shifted, five names with the matrix of check 1 and 2 together keep their nodes.
nodes 3
sticky domain
row www.example.com ok ok ok
row auth.example.com ok ok ok
row api.example.com ok ok ok
row dead.example.com ok ok ok
row other.test ok ok ok
start
home auth.example.com
home dead.example.com
note round 1: all served
req www.example.com
req api.example.com
req other.test
rowh auth.example.com home=X other=ok
rowh dead.example.com home=X other=X
note round 2: auth refused on its home, dead refused everywhere
req auth.example.com 2
req dead.example.com 6
req www.example.com
req api.example.com
req other.test
note round 3: the same names again
req www.example.com
req api.example.com
req other.test
req auth.example.com
req dead.example.com
clientlog
