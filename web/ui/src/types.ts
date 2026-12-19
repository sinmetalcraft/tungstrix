// JSON shapes mirrored from the ADK v2 REST API
// (google.golang.org/adk/v2/server/adkrest).

export interface Me {
  userId: string;
  email?: string;
}

export interface AppConfig {
  logoutURL: string;
}

export interface Session {
  id: string;
  appName: string;
  userId: string;
  lastUpdateTime: number;
  events: AdkEvent[];
  state: Record<string, unknown> | null;
}

export interface AdkEvent {
  id: string;
  time?: number;
  timestamp?: number;
  invocationId: string;
  branch?: string;
  author: string;
  partial?: boolean;
  longRunningToolIds?: string[] | null;
  content: GenAIContent | null;
  groundingMetadata?: unknown;
  turnComplete?: boolean;
  interrupted?: boolean;
  errorCode?: string;
  errorMessage?: string;
  actions?: { stateDelta: unknown; artifactDelta: unknown };
}

export interface GenAIContent {
  role?: string;
  parts: GenAIPart[];
}

export interface GenAIPart {
  text?: string;
  thought?: boolean;
  functionCall?: { name: string; args: Record<string, unknown> };
  functionResponse?: { name: string; response: Record<string, unknown> };
  inlineData?: unknown;
}

// UI-side message model. One UIMessage = one rendered bubble. The reducer
// in App.tsx turns a stream of AdkEvent into a list of these.
export type UIMessage =
  | UserMessage
  | AgentTextMessage
  | ToolCallMessage
  | ToolResponseMessage;

export interface BaseMessage {
  id: string;
  status: 'pending' | 'streaming' | 'done' | 'failed';
  errorMessage?: string;
}

export interface UserMessage extends BaseMessage {
  kind: 'user';
  text: string;
  /** Resend this exact message; populated when status === 'failed'. */
  retry?: () => void;
}

export interface AgentTextMessage extends BaseMessage {
  kind: 'agent';
  author: string;
  text: string;
}

export interface ToolCallMessage extends BaseMessage {
  kind: 'tool-call';
  author: string;
  name: string;
  args: Record<string, unknown>;
}

export interface ToolResponseMessage extends BaseMessage {
  kind: 'tool-response';
  author: string;
  name: string;
  response: Record<string, unknown>;
}
