import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";
import { ConnectionProvider } from "./connection";
import { Settings } from "./Settings";
import "./styles.css";
ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <ConnectionProvider>
      <App Settings={Settings} />
    </ConnectionProvider>
  </React.StrictMode>,
);
