package clashapi

import "github.com/sagernet/sing-box/common/lxprobe"

// delayErrorLx adds to upstream's answer what the node said about its tunnel (lx: SPEC
// 015 §3.8); any other failure keeps upstream's words.
func delayErrorLx(answer *HTTPError, probe *lxprobe.Node, refused bool, err error) *HTTPError {
	if err == nil {
		return answer
	}
	if !refused {
		explained := probe.Explain(err)
		if explained.Error() == err.Error() {
			return answer
		}
		err = explained
	}
	return newError(answer.Message + ": " + err.Error())
}
