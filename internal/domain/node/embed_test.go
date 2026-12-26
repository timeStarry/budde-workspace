package node

import "testing"

func TestExtractEmbeddedNodeIDs(t *testing.T) {
	id1 := "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	id2 := "01ARZ3NDEKTSV4RRFFQ69G5FAW"
	md := "# Title\n\nLink [[" + id2 + "|Ref]]\n\n![[" + id1 + "|display=card,height=420]]\n\n```\n![[" + id2 + "]]\n```\n\n![[" + id1 + "]]\n"
	got := ExtractEmbeddedNodeIDs(md)
	if len(got) != 1 || got[0] != id1 {
		t.Fatalf("ExtractEmbeddedNodeIDs = %v, want [%s]", got, id1)
	}
}
