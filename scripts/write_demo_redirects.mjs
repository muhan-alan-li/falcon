import { writeFileSync } from "node:fs";

// Cloudflare Pages needs a rewrite so a direct link reaches the client router.
writeFileSync("web/dist-demo/_redirects", "/*  /index.html  200\n");
