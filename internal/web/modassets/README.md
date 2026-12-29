# Files of the built-in modules

One folder per module ID of `module.All`, for example `ai/script.js`. The shell serves a folder below
`/assets/m/<id>/` only while the module is on for the tenant, answers 404 where the instance does not allow it, and names
`script.js` in the page of the workspace only while the module is on and not hidden for the person, after the register
of modules (`assets/app/modules.js`) and before the shell. The script registers itself with `UDModules.register` (see
[docs/modules.md](../../../docs/modules.md#the-script-of-a-module)). A folder whose name is no module ID stops the start.
