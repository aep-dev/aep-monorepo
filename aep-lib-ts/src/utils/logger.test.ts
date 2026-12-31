import { jest } from "@jest/globals";
import { logger } from "./logger.js";

describe("logger", () => {
  afterEach(() => {
    jest.restoreAllMocks();
  });

  it("writes diagnostic logs to stderr rather than stdout", () => {
    const logSpy = jest.spyOn(console, "log").mockImplementation(() => {});
    const errorSpy = jest.spyOn(console, "error").mockImplementation(() => {});

    logger.info("test stderr message");

    expect(logSpy).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalledTimes(1);
    expect(String(errorSpy.mock.calls[0][0])).toContain("test stderr message");
  });
});
