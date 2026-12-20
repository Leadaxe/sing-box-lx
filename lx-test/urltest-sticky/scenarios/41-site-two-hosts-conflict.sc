# Scenario 41: pool of three. d1 (api) is served only through the node H where the site starts, d2 (auth) is refused through H and served through the other two (H = home of www; the table in the algorithm calls H n1).
nodes 3
sticky base_domain
row www.example.com ok ok ok
row api.example.com ok ok ok
row auth.example.com ok ok ok
start
home www.example.com
req www.example.com
rowh api.example.com home=ok other=X site=www.example.com
rowh auth.example.com home=X other=ok site=www.example.com
note d2 (auth), then d1 (api), then d2 again
req auth.example.com
req api.example.com
req auth.example.com
req www.example.com
note more rounds of d2 and d1 (the count of the site is spent, K7 holds it)
req auth.example.com
req api.example.com
req auth.example.com
req api.example.com
note d1 alone: it walks to the node that serves it, its answer there must move nothing
req api.example.com 3
req auth.example.com
req www.example.com
clientlog
note group log lines, anything but connections
grouplog
note a manual run of the group instead of waiting for the planned one
check
note after the check: the count starts again
req auth.example.com
req api.example.com
req auth.example.com
req api.example.com
req auth.example.com
req api.example.com
clientlog
note the whole group log at the end
grouplog
