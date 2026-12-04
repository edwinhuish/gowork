import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/whatsapp-plugin/api": {
        target: "http://127.0.0.1:3100",
        rewrite: (path) => path.replace(/^\/whatsapp-plugin\/api/u, "/api"),
      },
      "/whatsapp-plugin/socket.io": {
        target: "http://127.0.0.1:3100",
        ws: true,
        rewrite: (path) => path.replace(/^\/whatsapp-plugin\/socket\.io/u, "/socket.io"),
      },
      "/whatsapp-plugin": {
        target: "http://127.0.0.1:5193",
        ws: true,
      },
      // 默认指向本仓库后端的开发端口 8080（apps/server，task server:dev）。
      // 要连别的后端请显式给 VITE_API_TARGET，不要改默认值。
      "/uploads": process.env.VITE_API_TARGET || "http://127.0.0.1:8080",
      "/api": process.env.VITE_API_TARGET || "http://127.0.0.1:8080",
    },
  },
});
