export type AgentConfig = {
  host: string;
  port: number;
  token: string;
  workspaceRoot: string;
  hostWorkspaceRoot: string;
  scannerNetwork: string;
  redisUrl: string;
  redisHost: string;
  redisPort: number;
  redisPassword: string;
  ollamaBaseUrl: string;
  ollamaModel: string;
  temperature: number;
  maxRetries: number;
  maxSteps: number;
  sandboxImage: string;
  hostDocker: boolean;
};

function getenv(key: string, fallback = ""): string {
  const value = process.env[key]?.trim();
  return value || fallback;
}

function getenvInt(key: string, fallback: number): number {
  const raw = process.env[key]?.trim();
  if (!raw) return fallback;
  const n = Number(raw);
  return Number.isFinite(n) ? n : fallback;
}

export function loadConfig(): AgentConfig {
  return {
    host: getenv("AGENT_HOST", "127.0.0.1"),
    port: getenvInt("AGENT_PORT", 8088),
    token: getenv("AGENT_TOKEN"),
    workspaceRoot: getenv("AGENT_WORKSPACE"),
    hostWorkspaceRoot: getenv("AGENT_HOST_WORKSPACE"),
    scannerNetwork: getenv("SCANNER_NETWORK", "none"),
    redisUrl: getenv("REDIS_URL"),
    redisHost: getenv("REDIS_HOST", "127.0.0.1"),
    redisPort: getenvInt("REDIS_PORT", 6379),
    redisPassword: getenv("REDIS_PASSWORD"),
    ollamaBaseUrl: getenv("OLLAMA_BASE_URL", "http://127.0.0.1:11434").replace(/\/$/, ""),
    ollamaModel: getenv("OLLAMA_MODEL", "mistral:latest"),
    temperature: getenvInt("AGENT_TEMPERATURE", 0),
    maxRetries: getenvInt("AGENT_MAX_RETRIES", 3),
    maxSteps: getenvInt("AGENT_MAX_STEPS", 20),
    sandboxImage: getenv("AGENT_SANDBOX_IMAGE", "bugcode-shield-sandbox"),
    hostDocker: getenv("AGENT_DOCKER", "1") !== "0",
  };
}
