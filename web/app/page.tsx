import Connect from "./components/Connect";
import History from "./components/History";
import KillSwitch from "./components/KillSwitch";
import OpenOrders from "./components/OpenOrders";
import Mismatches from "./components/Mismatches";
import Trade from "./components/Trade";

export default function Home() {
  return (
    <main>
      <h1>I Watch The Moon</h1>
      <Connect />
      <div style={{ display: "flex", gap: "2rem", alignItems: "flex-start", flexWrap: "wrap" }}>
        <KillSwitch />
        <OpenOrders />
      </div>
      <Trade />
      <History />
      <Mismatches />
    </main>
  );
}
