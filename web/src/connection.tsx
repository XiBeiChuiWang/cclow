import type { Connection } from "./types";
import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
export interface SavedState {
  activeId: string;
  connections: Connection[];
}
const sessionKey = "cclow.connections.v1";
export const blankConnection = (): Connection => ({
  id: crypto.randomUUID(),
  name: "文档助手",
  baseUrl: "",
  tenantId: "docs",
  appKey: "",
  configKey: "",
  platformKey: "",
});
export function readSession(): SavedState | null {
  try {
    const value = JSON.parse(
      window.sessionStorage.getItem(sessionKey) || "null",
    );
    if (
      !value ||
      !Array.isArray(value.connections) ||
      !value.connections.length
    )
      return null;
    const fields = [
      "id",
      "name",
      "baseUrl",
      "tenantId",
      "appKey",
      "configKey",
      "platformKey",
    ];
    if (
      !value.connections.every((item: Record<string, unknown>) =>
        fields.every((field) => typeof item?.[field] === "string"),
      )
    )
      return null;
    if (
      !value.connections.some((item: Connection) => item.id === value.activeId)
    )
      return null;
    return value;
  } catch {
    return null;
  }
}
export function persistSession(state: SavedState, remember: boolean) {
  if (remember)
    window.sessionStorage.setItem(sessionKey, JSON.stringify(state));
  else window.sessionStorage.removeItem(sessionKey);
}
interface Connections {
  current: Connection;
  connections: Connection[];
  remember: boolean;
  select: (id: string) => void;
  save: (connection: Connection, remember: boolean) => void;
  remove: (id: string) => void;
}
const ConnectionContext = createContext<Connections | null>(null);
export function ConnectionProvider({ children }: { children: ReactNode }) {
  const [initial] = useState(readSession);
  const [connections, setConnections] = useState<Connection[]>(
    () => initial?.connections || [blankConnection()],
  );
  const [activeId, select] = useState(
    () => initial?.activeId || connections[0].id,
  );
  const [remember, setRemember] = useState(!!initial);
  useEffect(() => {
    try {
      persistSession({ connections, activeId }, remember);
    } catch {
      /* Memory mode still works if storage is unavailable. */
    }
  }, [connections, activeId, remember]);
  const save = (connection: Connection, keep: boolean) => {
    setConnections((old) => [
      ...old.filter((v) => v.id !== connection.id),
      connection,
    ]);
    select(connection.id);
    setRemember(keep);
  };
  const remove = (id: string) => {
    const rest = connections.filter((v) => v.id !== id);
    if (!rest.length) rest.push(blankConnection());
    setConnections(rest);
    select(rest[0].id);
  };
  return (
    <ConnectionContext.Provider
      value={{
        current: connections.find((v) => v.id === activeId) || connections[0],
        connections,
        remember,
        select,
        save,
        remove,
      }}
    >
      {children}
    </ConnectionContext.Provider>
  );
}
export function useConnections() {
  const value = useContext(ConnectionContext);
  if (!value) throw new Error("ConnectionProvider required");
  return value;
}
