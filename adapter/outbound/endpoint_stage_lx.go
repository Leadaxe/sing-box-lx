package outbound

import "github.com/sagernet/sing-box/adapter"

// StartEndpointStage runs one start stage of a single endpoint in its own
// scope, the way Start runs it for every endpoint. lx: SPEC 198 — the `tools`
// commands stop after the pre-start and bring only the endpoint of `-o` and
// its detour endpoints through the stages after it.
func (m *Manager) StartEndpointStage(endpoint adapter.Endpoint, stage adapter.StartStage) error {
	return m.endpointsLx.scope(endpoint).Start("endpoint/"+endpoint.Type()+"["+endpoint.Tag()+"]", endpoint, stage)
}
