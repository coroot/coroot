package overview

import (
	"encoding/json"
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
)

func TestRenderNodesPreservesSameHostnameIdentities(t *testing.T) {
	w := model.NewWorld(0, 1, 1, 1)
	// Cloned machine IDs must remain distinct through their system UUIDs.
	for _, uuid := range []string{"system-a", "system-b"} {
		n := model.NewNode("cluster", model.NewNodeId("cloned-machine", uuid))
		n.Name.Update(timeseries.NewWithData(0, 1, []float32{1}), "same-hostname")
		w.Nodes = append(w.Nodes, n)
	}
	nodes := RenderNodes(w, nil)
	if len(nodes) != 2 {
		t.Fatalf("lost nodes: %d", len(nodes))
	}
	data, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for i, uuid := range []string{"system-a", "system-b"} {
		if rows[i]["name"] != "same-hostname" || rows[i]["machine_id"] != "cloned-machine" || rows[i]["system_uuid"] != uuid {
			t.Fatalf("identity lost: %v", rows[i])
		}
	}
}
