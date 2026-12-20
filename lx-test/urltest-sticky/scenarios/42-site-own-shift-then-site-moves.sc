# Scenario 42: auth has a shift of its own (refused on the site's node H and on H+1, no answer yet), then the base key moves
# after an ANSWER to api (refused on H, served on H+1 and H+2): K6 erases the record of auth, auth stands on the new slot.
nodes 3
sticky base_domain
row www.example.com ok ok ok
row api.example.com ok ok ok
row auth.example.com ok ok ok
start
home www.example.com
req www.example.com
rowh auth.example.com home=X h1=X h2=ok site=www.example.com
req auth.example.com 1
note api: refused on the site's node, answered on the next one: the site moves, auth loses its shift
rowh api.example.com home=X h1=ok h2=ok site=www.example.com
req api.example.com 2
req www.example.com
note auth now stands on the new slot of the site, where it is refused: K1 shifts it again, its answer moves the site within K7
req auth.example.com 3
req www.example.com
req api.example.com
clientlog
