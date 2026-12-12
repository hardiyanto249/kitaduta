module.exports = {
  apps: [
    {
      name: "lazmitra-app",
      script: "node_modules/next/dist/bin/next",
      args: "start -p 3011 -H 127.0.0.1",
      cwd: "/home/yanhardiyanto/lazmitra-app",
      instances: 1,
      exec_mode: "fork",
      autorestart: true,
      watch: false,
      max_memory_restart: "350M",
      node_args: "--max-old-space-size=320",
      env: {
        NODE_ENV: "production",
        PORT: "3011",
        PG_POOL_MAX: "5",
      },
    },
  ],
};
