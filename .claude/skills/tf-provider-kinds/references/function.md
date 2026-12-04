# Provider-defined function

Up: [tf-provider-kinds](../SKILL.md)

See also: [resource](resource.md), [data-source](data-source.md), [ephemeral-resource](ephemeral-resource.md), [action](action.md), [list-resource](list-resource.md)

## Skeleton

Worked example, labelled as such: copied from [functions.go](../../../../internal/provider/functions.go) and [functions_provider.go](../../../../internal/provider/functions_provider.go) in terraform-provider-gns3, with `console_address` only and its description shortened. `// [gns3]` marks what is specific to this provider.

```go
var _ function.Function = (*consoleAddressFunction)(nil)

type consoleAddressFunction struct{} // no client: functions get no provider data

func newConsoleAddressFunction() function.Function { return &consoleAddressFunction{} }

func (f *consoleAddressFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "console_address" // called as provider::gns3::console_address
}

func (f *consoleAddressFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary:             "Joins a console host and port into host:port",
		MarkdownDescription: "Joins a console host and a console port into `host:port`, ...",
		Parameters: []function.Parameter{
			function.StringParameter{Name: "host", MarkdownDescription: "..."},
			function.Int64Parameter{Name: "console", MarkdownDescription: "..."},
		},
		Return: function.StringReturn{},
	}
}

func (f *consoleAddressFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var host string
	var console int64
	resp.Error = req.Arguments.Get(ctx, &host, &console)
	if resp.Error != nil {
		return
	}
	if host == "" {
		resp.Error = function.NewArgumentFuncError(0, "host must not be empty") // 0 = argument position
		return
	}
	if console < 1 || console > 65535 { // [gns3] validation rule
		resp.Error = function.NewArgumentFuncError(1, fmt.Sprintf("console must be between 1 and 65535, got %d", console))
		return
	}
	resp.Error = resp.Result.Set(ctx, net.JoinHostPort(host, strconv.FormatInt(console, 10)))
}

// functions_provider.go
func (p *gns3Provider) Functions(_ context.Context) []func() function.Function {
	return []func() function.Function{
		newConsoleAddressFunction,
		newNodeNameFunction,
	}
}
```

## Notes

- **Errors.** Functions report errors through `resp.Error` (a `*function.FuncError`), not through `Diagnostics`.
- **Purity.** The functions here are pure. The provider block still has to configure, because Terraform configures the provider before it evaluates outputs. That is why `TestFunctionsConfig` points the provider at the fake server.
- **Minimum.** Terraform 1.8 (pinned go doc for `provider.ProviderWithFunctions`). Tests gate on `tfversion.SkipBelow(tfversion.Version1_8_0)`.
- **Example.** `examples/functions/<name>/function.tf`.
