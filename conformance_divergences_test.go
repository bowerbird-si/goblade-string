package stringblade

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

// These cases pin both the native Go result and the exact PHP fixture outcome
// (either an exception or the exact PHP output/exit code).
var divergences = map[string]expectedDivergence{
	"blade.debug-dd":                             {kind: ErrRender, message: "@dd requires a registered extension", phpOut: strPtr("A 42\n"), phpExit: intPtr(1)},
	"blade.debug-dump":                           {kind: ErrRender, message: "@dump requires a registered extension", phpOut: strPtr("A 42\n B")},
	"blade.errors-missing-function":              {kind: ErrRender, message: "identifier \"oracle_does_not_exist\"", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Call to undefined function oracle_does_not_exist() (View: )"}},
	"blade.errors-missing-variable":              {kind: ErrRender, message: "identifier \"missing\"", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Undefined variable $missing (View: )"}},
	"blade.errors-missing-view":                  {kind: ErrLoad, message: "nope: goblade: missing view", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "View [nope] not found. (View: )"}},
	"blade.errors-unbalanced-echo":               {kind: ErrCompile, message: "unclosed echo", phpOut: strPtr("{{ $name }")},
	"blade.errors-unterminated-if":               {kind: ErrCompile, message: "expected @endif", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "syntax error, unexpected end of file, expecting \"elseif\" or \"else\" or \"endif\" (View: )"}},
	"blade.php-blocks-directive":                 {kind: ErrCompile, message: "PHP is migration-only; use @code for Go-first statements", phpOut: strPtr("php")},
	"blade.php-blocks-tag":                       {kind: ErrCompile, message: "PHP is migration-only; use @code for Go-first statements", phpOut: strPtr("php")},
	"db.cache.expiry-invalid-date":               {out: "body", php: &phpFailure{Class: "Carbon\\Exceptions\\InvalidFormatException", Message: "Could not parse 'not-a-date': Failed to parse time string (not-a-date) at position 0 (n): The timezone could not be found in the database"}},
	"db.compiler.compile-direct":                 {out: "compile", phpOut: strPtr("compile")},
	"db.field-type":                              {kind: ErrMissingField, message: "", php: &phpFailure{Class: "TypeError", Message: "str_contains(): Argument #1 ($haystack) must be of type string, array given"}},
	"db.gather-data":                             {out: "shared", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Undefined variable $site (View: <base>)"}},
	"db.includes-extends":                        {out: "child\n", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Undefined variable $__env (View: <base>)"}},
	"db.includes-include":                        {out: "included", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Undefined variable $__env (View: <base>)"}},
	"db.missing-field":                           {kind: ErrMissingField, message: "", phpOut: strPtr("")},
	"db.render-callback-wrap":                    {out: "body", phpOut: strPtr("[body]")},
	"db.storage-directory-missing":               {out: "body", php: &phpFailure{Class: "ErrorException", Message: "file_put_contents(<tmp>/no-db-storage/app/db-blade-compiler/views/0a8253d4700790865205ec0136d4fdf9): Failed to open stream: No such file or directory"}},
	"string.compiler.compile":                    {kind: ErrCompile, message: "PHP is migration-only; use @code for Go-first statements", phpOut: strPtr("<?php echo \"tail\"; ?>")},
	"string.compiler.compile-string":             {out: "Hi value", phpOut: strPtr("Hi <?php echo e($word); ?>")},
	"string.compiler.custom-tags":                {out: "[[ word ]]|<% word %>|(( word ))", phpOut: strPtr("&lt;b&gt;|<b>|&lt;b&gt;")},
	"string.compiler.echo-format":                {out: "&lt;B&gt;", phpOut: strPtr("<B>")},
	"string.compiler.path-explicit":              {out: "body", phpOut: strPtr("logical-key")},
	"string.compiler.path-random":                {out: "", phpOut: strPtr(`{"key_length":40,"same_path":true,"path_uses_key":true}`)},
	"string.compiler.set-view-data":              {out: "Hi value", phpOut: strPtr("Hi <?php echo e($word); ?>")},
	"string.compiler.text-reuse-time":            {out: "TTL", php: &phpFailure{Class: "TypeError", Message: "Unsupported operand types: int + string"}},
	"string.config.autoload-directives-enabled":  {out: "LOUD", php: &phpFailure{Class: "Illuminate\\Contracts\\Container\\BindingResolutionException", Message: "Target class [stringblade.compiler] does not exist."}},
	"string.custom-conditions-string-only":       {out: "open ", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "Undefined array key \"oracleOpen\" (View: )"}},
	"string.facade":                              {out: "body", php: &phpFailure{Class: "TypeError", Message: "Cannot access offset of type Wpb\\String_Blade_Compiler\\Compilers\\StringBladeCompiler in isset or empty"}},
	"string.file-compiler.force-binding":         {out: "file view", php: &phpFailure{Class: "Error", Message: "Call to undefined method Illuminate\\View\\Compilers\\BladeCompiler::setForceTemplateRecompile()"}},
	"string.finder-namespaces-recreated-factory": {out: "Namespaced", php: &phpFailure{Class: "Illuminate\\View\\ViewException", Message: "No hint path defined for [pkg]. (View: )"}},
	"string.finder-namespaces-resolved-factory":  {out: "Namespaced", php: &phpFailure{Class: "InvalidArgumentException", Message: "Engine [stringblade] not found."}},
	"string.is-timestamp":                        {out: "", phpOut: strPtr("[true,false]")},
	"string.options.ttl-fresh":                   {out: "B one", phpOut: strPtr("A one")},
	"string.provider.bindings":                   {out: "", phpOut: strPtr(`["Wpb\\String_Blade_Compiler\\Factory","Illuminate\\View\\FileViewFinder","Illuminate\\View\\Compilers\\BladeCompiler","Illuminate\\View\\Engines\\EngineResolver","Wpb\\String_Blade_Compiler\\Compilers\\StringBladeCompiler"]`)},
	"string.provider.engine-resolver-missing":    {out: "", php: &phpFailure{Class: "InvalidArgumentException", Message: "Engine [nope] not found."}},
	"string.provider.engine-resolver-resolved":   {out: "", phpOut: strPtr(`Wpb\String_Blade_Compiler\Engines\CompilerEngine`)},
	"string.provider.provides":                   {out: "", phpOut: strPtr(`["Wpb\\String_Blade_Compiler\\StringBlade","view","Wpb\\String_Blade_Compiler\\ViewFactory"]`)},
	"string.view.magic-call":                     {out: "body", php: &phpFailure{Class: "BadMethodCallException", Message: "Method Wpb\\String_Blade_Compiler\\StringView::unknownOracleMethod does not exist."}},
}
