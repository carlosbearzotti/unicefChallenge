// Roda o hardhat test com estatísticas de gas (flag nativa do Hardhat 3, cross-platform).
import { spawnSync } from "child_process";

const r = spawnSync("npx", ["hardhat", "test", "--gas-stats"], { stdio: "inherit", shell: true });
process.exit(r.status || 0);
