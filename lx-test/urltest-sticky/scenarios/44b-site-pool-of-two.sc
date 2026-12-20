# Scenario 44, pool of two slots: d1 (api) is served only through n2, d2 (auth) only through n1.
nodes 2
sticky base_domain
row www.example.com ok ok
row api.example.com ok ok
row auth.example.com ok ok
start
home www.example.com
req www.example.com
rowh api.example.com n1=X n2=ok
rowh auth.example.com n1=ok n2=X
note d1 moves the site to n2, d2 moves it back to n1
req api.example.com 2
req auth.example.com 2
req api.example.com 2
req www.example.com
clientlog
