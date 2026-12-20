# Scenario 39 (new core: sticky ["base_domain|dest_ip"]; on the old core use sticky domain): host auth is refused on the
# site's node and served on the neighbour, the other hosts of the site are served everywhere.
nodes 3
sticky base_domain
row www.example.com ok ok ok
row auth.example.com ok ok ok
row api.example.com ok ok ok
row other.test ok ok ok
start
home www.example.com
req www.example.com
req api.example.com
rowh auth.example.com home=X other=ok site=www.example.com
req auth.example.com 2
note the site after the move
req www.example.com 2
req api.example.com 2
req auth.example.com 2
req other.test 2
clientlog
