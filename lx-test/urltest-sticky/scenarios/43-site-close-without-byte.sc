# Scenario 43: all nodes are vless (a refused destination closes the stream without a byte, no code). auth is "refused" on the site's node.
nodes 3
proto vless vless vless
sticky base_domain
row www.example.com ok ok ok
row api.example.com ok ok ok
row auth.example.com ok ok ok
start
home www.example.com
req www.example.com
rowh auth.example.com home=X other=ok site=www.example.com
note a close without a byte has no retry; the shift needs a second close with an ANSWER through the node to another key between them
req auth.example.com
req www.example.com
req auth.example.com
req www.example.com
req auth.example.com 3
req api.example.com
req www.example.com
clientlog
