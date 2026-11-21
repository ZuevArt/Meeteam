import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import ParserLab from "./ParserLab";
import Prototype from "./Prototype";
import "./styles.css";

const isLabPage =
  window.location.pathname.replace(/\/+$/, "") === "/parser-lab";
document.title = isLabPage
  ? "Meeteam — лаборатория парсера"
  : "Meeteam — каталог событий";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    {import.meta.env.VITE_LEGACY_POC === "true" ? (
      isLabPage ? (
        <ParserLab />
      ) : (
        <App />
      )
    ) : (
      <Prototype />
    )}
  </React.StrictMode>,
);
