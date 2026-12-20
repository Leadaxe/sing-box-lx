# Scenario 44, pool of one slot: there is no other slot to answer from.
nodes 1
sticky base_domain
row www.example.com ok
row api.example.com ok
row auth.example.com ok
start
req www.example.com
row auth.example.com X
req auth.example.com 2
req www.example.com
clientlog
