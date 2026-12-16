package provider

import (
	"context"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func versionDataSourceTestCase(env testEnv) resource.TestCase {
	// A live server may be 2.2.x (v2) or 3.x (v3); the fake is 2.2.
	versionRe, api := regexp.MustCompile(`^2\.2\.`), "v2"
	if env.fake == nil {
		if _, err := env.client.GetVersion(context.Background()); err == nil && env.client.APIVersion() == "v3" {
			versionRe, api = regexp.MustCompile(`^3\.`), "v3"
		}
	}
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: env.providerBlock + "data \"gns3_version\" \"server\" {}\n",
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestMatchResourceAttr("data.gns3_version.server", "version", versionRe),
				resource.TestCheckResourceAttrSet("data.gns3_version.server", "local"),
				resource.TestCheckResourceAttr("data.gns3_version.server", "api_version", api),
			),
		}},
	}
}

func TestVersionDataSource(t *testing.T) { resource.UnitTest(t, versionDataSourceTestCase(unitEnv(t))) }

func TestAccVersionDataSource(t *testing.T) { resource.Test(t, versionDataSourceTestCase(accEnv(t))) }
