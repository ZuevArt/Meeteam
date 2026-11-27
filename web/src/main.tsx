import React from "react";
import ReactDOM from "react-dom/client";
import Prototype from "./Prototype";
import "./styles.css";

document.title = "Meeteam — хакатоны и команды";
ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <Prototype />
  </React.StrictMode>,
);
