# Scenario 40: host dead is refused through every node, the other hosts are served everywhere: the site must not move.
nodes 3
sticky base_domain
row www.example.com ok ok ok
row api.example.com ok ok ok
row dead.example.com ok ok ok
row other.test ok ok ok
start
home www.example.com
req www.example.com
req api.example.com
rowh dead.example.com home=X other=X site=www.example.com
req dead.example.com 6
note the site after that
req www.example.com 2
req api.example.com 2
req other.test
clientlog
