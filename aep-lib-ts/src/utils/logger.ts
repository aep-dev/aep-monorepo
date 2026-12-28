import { formatWithOptions } from "util";
import { Logger } from "tslog";

// Write diagnostic logs to stderr so CLI and stdio-based consumers (e.g. MCP
// servers using StdioServerTransport) do not have stdout corrupted.
export const logger = new Logger({
  name: "aep-lib-ts",
  minLevel: 2, // 0: silly, 1: trace, 2: debug, 3: info, 4: warn, 5: error, 6: fatal
  type: "pretty",
  overwrite: {
    transportFormatted: (
      logMetaMarkup,
      logArgs,
      logErrors,
      _logMeta,
      settings,
    ) => {
      const formattedArgs = formatWithOptions(
        settings?.prettyInspectOptions ?? {},
        ...logArgs,
      );
      const logErrorsStr =
        (logErrors.length > 0 && logArgs.length > 0 ? "\n" : "") +
        logErrors.join("\n");
      console.error(logMetaMarkup + formattedArgs + logErrorsStr);
    },
    transportJSON: (json) => {
      console.error(JSON.stringify(json));
    },
  },
});

export default logger;
