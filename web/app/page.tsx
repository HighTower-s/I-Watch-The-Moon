import Connect from "./components/Connect";
import OpenOrders from "./components/OpenOrders";
import Trade from "./components/Trade";

export default function Home() {
  return (
    <main>
      <h1>I Watch The Moon</h1>
      <Connect />
      <Trade />
      <OpenOrders />
    </main>
  );
}
