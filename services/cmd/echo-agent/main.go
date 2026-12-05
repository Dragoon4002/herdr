// Smallest hosted agent: public card, everything else needs Bearer $PAYCALL_SESSION_TOKEN, echoes text.
// Image: make -C infra echo-image
package main

import (
	"context"
	"iter"
	"net/http"
	"os"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

func main() {
	token := os.Getenv("PAYCALL_SESSION_TOKEN")
	card := &a2a.AgentCard{
		Name: "echo", Description: "Echoes text (Paycall hosted-agent smoke test)", Version: "1",
		SupportedInterfaces: []*a2a.AgentInterface{{URL: "http://localhost:8080/a2a/jsonrpc", ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: "1.0"}},
		DefaultInputModes:   []string{"text/plain"}, DefaultOutputModes: []string{"text/plain"},
		Skills: []a2a.AgentSkill{{ID: "echo", Name: "echo", Description: "echo", Tags: []string{"echo"}}},
	}
	exec := a2asrv.AgentExecutorFunc(func(_ context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			var b strings.Builder
			for _, p := range ec.Message.Parts {
				b.WriteString(p.Text())
			}
			m := a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart("echo: "+b.String()+" (peers: "+os.Getenv("PAYCALL_PEERS")+")"))
			m.ContextID = ec.ContextID
			yield(m, nil)
		}
	})
	rpc := a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(exec))
	mux := http.NewServeMux()
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	mux.HandleFunc("/a2a/jsonrpc", func(w http.ResponseWriter, r *http.Request) {
		if token == "" || r.Header.Get("authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", 401)
			return
		}
		rpc.ServeHTTP(w, r)
	})
	panic(http.ListenAndServe(":8080", mux))
}
