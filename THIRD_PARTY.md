# Third-party software

The independent integration uses the unmodified Windows x64 executable and both license files from [dsh-rtk-workbench-win32-x64 1.3.2](https://www.npmjs.com/package/dsh-rtk-workbench-win32-x64/v/1.3.2), packaged by [DSH RTK Workbench](https://github.com/YunaAloft/dsh-rtk-workbench). [RTK](https://github.com/rtk-ai/rtk) is maintained upstream. This adapter is independent of OpenAI and the RTK and DSH maintainers.

The package declares Apache-2.0 AND BUSL-1.1. **rtk-engine is licensed under Business Source License 1.1**, copyright 2026 RTK AI Labs. See the complete original texts in src/LICENSE and src/LICENSE-ENGINE in the release. Keep both with every copy of the executable. The adapter repository does not grant additional upstream rights. Run scripts/prepare.ps1 to materialize those files in a source checkout. The script pins archive SHA-512 and executable SHA-256 before use.
