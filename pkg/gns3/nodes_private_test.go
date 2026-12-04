package gns3

import (
	"context"
	"testing"
)

const (
	privateProject = "152b9fe9-0d05-4c36-8215-963d1ee552d7"
	privateNode    = "b6e9107b-28a7-4c06-83b7-bdfe698b7fef"
	privateFile    = "configs/i1_private-config.cfg"
	privateConfig  = "enable secret 5 $1$abcd$efgh\nusername admin\n"
)

// TestDynamipsPrivateConfigFile replays the private config file round trip on
// a dynamips router: missing, written, read back byte for byte.
func TestDynamipsPrivateConfigFile(t *testing.T) {
	c := replay(t, "nodes/file_read_private_404", "nodes/file_write_private", "nodes/file_read_private")
	ctx := context.Background()
	if _, err := c.ReadNodeFile(ctx, privateProject, privateNode, privateFile); !IsNotFound(err) {
		t.Fatalf("read before write: %v, want 404", err)
	}
	if err := c.WriteNodeFile(ctx, privateProject, privateNode, privateFile, []byte(privateConfig)); err != nil {
		t.Fatal(err)
	}
	got, err := c.ReadNodeFile(ctx, privateProject, privateNode, privateFile)
	if err != nil || string(got) != privateConfig {
		t.Fatalf("got %q, %v", got, err)
	}
}
