/// <reference types="vite/client" />

type WailsMethod = (...args: unknown[]) => Promise<unknown>;

interface Window {
  webkit?: {
    messageHandlers?: {
      openExternal?: {
        postMessage: (url: string) => void;
      };
    };
  };
  go?: {
    App?: Record<string, WailsMethod>;
  };
  runtime?: {
    LogInfo?: (message: string) => void;
  };
}
