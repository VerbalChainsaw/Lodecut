'use strict';
// Optional compatibility for v1.0 manual commands. The automatic hook never loads Node.
const {spawnSync}=require('node:child_process');
const args=process.argv.slice(2);
if(!args.length)process.exit(2);
const r=spawnSync(require('node:path').join(__dirname,'rtk-codex.exe'),args,{stdio:'inherit',windowsHide:true});
if(r.error) console.error(r.error.message);
process.exitCode=r.status??1;
