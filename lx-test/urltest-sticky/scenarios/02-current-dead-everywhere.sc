# Check 2 on the current core: a name refused through every node walks the pool and comes back to its own node.
nodes 3
sticky domain
row www.example.com ok ok ok
row dead.example.com ok ok ok
row api.example.com ok ok ok
row other.test ok ok ok
start
home dead.example.com
req www.example.com
req api.example.com
req other.test
rowh dead.example.com home=X other=X
note dead.example.com refused on every node
req dead.example.com 6
note the other names after that
req www.example.com
req api.example.com
req other.test
clientlog
