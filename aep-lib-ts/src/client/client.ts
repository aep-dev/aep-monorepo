import { isAxiosError } from "axios";
import { Resource } from "../api/types.js";

export interface ClientRequestConfig {
  method?: string;
  url?: string;
  headers?: Record<string, string>;
  data?: unknown;
}

export interface ClientResponse {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  data: any;
  status?: number;
  statusText?: string;
  headers?: unknown;
}

export interface HttpClient {
  request(config: ClientRequestConfig): Promise<ClientResponse>;
}

export type RequestLoggingFunction = (
  ctx: unknown,
  req: ClientRequestConfig,
  ...args: unknown[]
) => void;
export type ResponseLoggingFunction = (
  ctx: unknown,
  resp: ClientResponse,
  ...args: unknown[]
) => void;

export class Client {
  private headers: Record<string, string>;
  private client: HttpClient;
  private requestLoggingFunction: RequestLoggingFunction;
  private responseLoggingFunction: ResponseLoggingFunction;

  constructor(
    client: HttpClient,
    headers: Record<string, string>,
    requestLoggingFunction: RequestLoggingFunction,
    responseLoggingFunction: ResponseLoggingFunction,
  ) {
    this.client = client;
    this.headers = headers;
    this.requestLoggingFunction = requestLoggingFunction;
    this.responseLoggingFunction = responseLoggingFunction;
  }

  async create(
    ctx: unknown,
    resource: Resource,
    serverUrl: string,
    body: Record<string, unknown>,
    parameters: Record<string, string>,
  ): Promise<Record<string, unknown>> {
    let suffix = "";
    if (resource.createMethod?.supportsUserSettableCreate) {
      const id = body.id;
      if (!id) {
        throw new Error(`id field not found in ${JSON.stringify(body)}`);
      }
      if (typeof id === "string") {
        suffix = `?id=${id}`;
      }
    }

    const url = this.basePath(ctx, resource, serverUrl, parameters, suffix);
    const response = await this.makeRequest(ctx, "POST", url, body);
    return response;
  }

  async list(
    ctx: unknown,
    resource: Resource,
    serverUrl: string,
    parameters: Record<string, string>,
  ): Promise<Record<string, unknown>[]> {
    const url = this.basePath(ctx, resource, serverUrl, parameters, "");
    const response = await this.makeRequest(ctx, "GET", url);

    const kebab = this.kebabToCamelCase(resource.plural);
    const lowerKebab =
      kebab.length > 1 ? kebab.charAt(0).toLowerCase() + kebab.slice(1) : "";

    const possibleKeys = ["results", resource.plural, kebab, lowerKebab];

    for (const key of possibleKeys) {
      if (response[key] && Array.isArray(response[key])) {
        return response[key].filter(
          (item: unknown) => typeof item === "object",
        ) as Record<string, unknown>[];
      }
    }

    throw new Error("No valid list key was found");
  }

  async get(
    ctx: unknown,
    serverUrl: string,
    path: string,
  ): Promise<Record<string, unknown>> {
    const url = `${serverUrl}/${path.replace(/^\//, "")}`;
    return this.makeRequest(ctx, "GET", url);
  }

  async getWithFullUrl(
    ctx: unknown,
    url: string,
  ): Promise<Record<string, unknown>> {
    return this.makeRequest(ctx, "GET", url);
  }

  async delete(ctx: unknown, serverUrl: string, path: string): Promise<void> {
    const url = `${serverUrl}/${path.replace(/^\//, "")}`;
    await this.makeRequest(ctx, "DELETE", url);
  }

  async update(
    ctx: unknown,
    serverUrl: string,
    path: string,
    body: Record<string, unknown>,
  ): Promise<Record<string, unknown>> {
    const url = `${serverUrl}/${path.replace(/^\//, "")}`;
    return this.makeRequest(ctx, "PATCH", url, body);
  }

  async apply(
    ctx: unknown,
    serverUrl: string,
    path: string,
    body: Record<string, unknown>,
  ): Promise<Record<string, unknown>> {
    const url = `${serverUrl}/${path.replace(/^\//, "")}`;
    return this.makeRequest(ctx, "PUT", url, body);
  }

  private async makeRequest(
    ctx: unknown,
    method: string,
    url: string,
    body?: Record<string, unknown>,
  ): Promise<Record<string, unknown>> {
    let payload = body;
    if (body && method !== "PATCH") {
      payload = { ...body };
      Object.keys(payload).forEach((key) => {
        if (payload![key] === null) {
          delete payload![key];
        }
      });
    }
    const config: ClientRequestConfig = {
      method,
      url,
      headers: this.headers,
      data: payload,
    };

    this.requestLoggingFunction(ctx, config);

    try {
      const response = await this.client.request(config);
      this.responseLoggingFunction(ctx, response);

      const data = response.data;
      this.checkErrors(data);
      return data;
    } catch (error: unknown) {
      if (isAxiosError(error) && error.response) {
        this.responseLoggingFunction(ctx, error.response);
        throw new Error(
          `Request failed: ${JSON.stringify(error.response.data)} for request ${JSON.stringify(config)}`,
        );
      }
      throw error;
    }
  }

  private checkErrors(response: Record<string, unknown>): void {
    if (response.error) {
      throw new Error(`Returned errors: ${JSON.stringify(response.error)}`);
    }
  }

  private basePath(
    ctx: unknown,
    resource: Resource,
    serverUrl: string,
    parameters: Record<string, string>,
    suffix: string,
  ): string {
    serverUrl = serverUrl.replace(/\/$/, "");
    const urlElems = [serverUrl];

    for (let i = 0; i < resource.patternElems.length - 1; i++) {
      const elem = resource.patternElems[i];
      if (i % 2 === 0) {
        urlElems.push(elem);
      } else {
        const paramName = elem.slice(1, -1);
        const value = parameters[paramName];
        if (!value) {
          throw new Error(
            `Parameter ${paramName} not found in parameters ${JSON.stringify(parameters)}`,
          );
        }

        const lastValue = value.split("/").pop() || value;
        urlElems.push(lastValue);
      }
    }

    let result = urlElems.join("/");
    if (suffix) {
      result += suffix;
    }
    return result;
  }

  private kebabToCamelCase(str: string): string {
    return str.replace(/-([a-z])/g, (_, letter) => letter.toUpperCase());
  }
}
