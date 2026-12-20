# Check 1 on the current core (sticky_hash ["domain"]): a name refused on its own node and served
# on the neighbours goes through a neighbour after the refusal; the other names stay.
nodes 3
sticky domain
row www.example.com ok ok ok
row auth.example.com ok ok ok
row api.example.com ok ok ok
row other.test ok ok ok
start
home auth.example.com
note first pass, everything served: where each name lives
req www.example.com
req api.example.com
req other.test
rowh auth.example.com home=X other=ok
note auth.example.com refused on its home node, served on the others
req auth.example.com 3
note the other names after that
req www.example.com
req api.example.com
req other.test
clientlog
