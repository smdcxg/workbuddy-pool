import React from "react";
import { createRoot } from "react-dom/client";
import App from "./App.jsx";
import { MotionConfig } from "./lib/motion.jsx";
import "./styles/tokens.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/components.css";
import "./styles/charts.css";
import "./styles/gateway.css";
import "./styles/dashboard.css";
import "./styles/controls.css";
import "./styles/motion.css";

createRoot(document.getElementById("root")).render(
  <React.StrictMode>
    <MotionConfig reducedMotion="user">
      <App />
    </MotionConfig>
  </React.StrictMode>
);
