import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { App } from "./App";
import { DemoControl } from "./demo/DemoControl";
import { installDemo } from "./demo";
import "./index.css";

const demo = import.meta.env.VITE_DEMO === "1";
if (demo) {
  installDemo();
}

const container = document.getElementById("root");
if (!container) {
  throw new Error("The root element is missing.");
}

createRoot(container).render(
  <StrictMode>
    <BrowserRouter>
      <App />
      {demo ? <DemoControl /> : null}
    </BrowserRouter>
  </StrictMode>,
);
