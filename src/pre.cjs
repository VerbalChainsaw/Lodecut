'use strict';
// Compatibility for sessions that loaded the former Node hook before upgrade.
require('node:child_process').spawnSync(require('node:path').join(__dirname,'rtk-codex.exe'),[],{stdio:'inherit',windowsHide:true});
