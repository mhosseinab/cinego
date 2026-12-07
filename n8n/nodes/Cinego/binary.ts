// SPDX-License-Identifier: Apache-2.0
import { spawn } from 'node:child_process';
import { isAbsolute } from 'node:path';

export interface BinaryRequest {
  operation: string;
  id?: string;
  query?: string;
  season?: number;
  limit?: number;
  offset?: number;
  region?: string;
  locale?: string;
  exclude_episodes?: boolean;
  format?: 'raw' | 'normalized';
  timeout_seconds?: number;
}

export interface BinaryErrorDetails {
  code: string;
  message: string;
  status?: number;
  retryable: boolean;
}

export class BinaryCallError extends Error {
  readonly details: BinaryErrorDetails;

  constructor(message: string, code = 'binary_error', details: Partial<BinaryErrorDetails> = {}) {
    super(message);
    this.name = 'BinaryCallError';
    this.details = { code, message, retryable: false, ...details };
  }
}

export interface BinaryOptions {
  binaryPath?: string;
  timeoutMs?: number;
  maxOutputBytes?: number;
  signal?: AbortSignal;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function resultFromEnvelope(text: string, code: number | null, operation: string): unknown {
  let envelope: unknown;
  try {
    envelope = JSON.parse(text);
  } catch {
    throw new BinaryCallError(
      `CineGo returned invalid JSON (exit code ${code ?? 'unavailable'}). Check that CINEGO_BINARY points to the supplied executable.`,
      'invalid_response',
    );
  }
  if (!isRecord(envelope) || typeof envelope.ok !== 'boolean') {
    throw new BinaryCallError('CineGo returned an invalid response envelope.', 'invalid_response');
  }
  // Configuration failures can occur before the executable decodes the request.
  // Only an error envelope may omit the operation; successful responses must match.
  if (
    (envelope.ok && envelope.operation !== operation) ||
    (!envelope.ok && envelope.operation !== undefined && envelope.operation !== '' && envelope.operation !== operation)
  ) {
    throw new BinaryCallError('CineGo returned a response for a different operation.', 'invalid_response');
  }
  if (!envelope.ok) {
    const error = envelope.error;
    if (!isRecord(error) || typeof error.message !== 'string' || typeof error.code !== 'string') {
      throw new BinaryCallError('CineGo returned an invalid error envelope.', 'invalid_response');
    }
    throw new BinaryCallError(error.message, error.code, {
      retryable: error.retryable === true,
      ...(typeof error.status === 'number' ? { status: error.status } : {}),
    });
  }
  if (code !== 0 || !Object.hasOwn(envelope, 'data')) {
    throw new BinaryCallError('CineGo did not complete successfully.', 'invalid_response');
  }
  return envelope.data;
}

/** Execute an administrator-selected binary. Workflow values are only ever JSON on stdin. */
export async function runBinary(request: BinaryRequest, options: BinaryOptions = {}): Promise<unknown> {
  const binaryPath = options.binaryPath ?? process.env.CINEGO_BINARY ?? '/usr/local/bin/cinego';
  if (!isAbsolute(binaryPath)) {
    throw new BinaryCallError('CINEGO_BINARY must be an absolute path.', 'invalid_configuration');
  }
  if (options.signal?.aborted) {
    throw new BinaryCallError('CineGo execution was canceled.', 'canceled');
  }
  const input = JSON.stringify(request);
  if (Buffer.byteLength(input, 'utf8') > 128 * 1024) {
    throw new BinaryCallError('CineGo request exceeds 128 KiB.', 'request_too_large');
  }
  const timeoutMs = options.timeoutMs ?? ((request.timeout_seconds ?? 30) * 1000 + 2000);
  const maxOutputBytes = options.maxOutputBytes ?? 32 * 1024 * 1024;
  if (!Number.isFinite(timeoutMs) || timeoutMs <= 0 || !Number.isFinite(maxOutputBytes) || maxOutputBytes <= 0) {
    throw new BinaryCallError('Invalid binary execution limits.', 'invalid_configuration');
  }

  return await new Promise<unknown>((resolve, reject) => {
    const child = spawn(binaryPath, ['live', 'run'], {
      shell: false,
      windowsHide: true,
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    const output: Buffer[] = [];
    let outputBytes = 0;
    let stderrBytes = 0;
    let settled = false;
    let forceKillTimer: NodeJS.Timeout | undefined;
    let timeoutTimer: NodeJS.Timeout | undefined;

    const cleanup = () => {
      if (timeoutTimer) clearTimeout(timeoutTimer);
      options.signal?.removeEventListener('abort', onAbort);
    };
    const fail = (error: Error) => {
      if (settled) return;
      settled = true;
      cleanup();
      reject(error);
    };
    const stop = (error: Error) => {
      if (settled) return;
      child.kill('SIGTERM');
      forceKillTimer = setTimeout(() => {
        if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL');
      }, 250);
      forceKillTimer.unref();
      fail(error);
    };
    const onAbort = () => stop(new BinaryCallError('CineGo execution was canceled.', 'canceled'));

    child.on('error', (error) => {
      fail(new BinaryCallError(`Could not start CineGo: ${error.message}`, 'binary_unavailable'));
    });
    child.stdout.on('data', (chunk: Buffer) => {
      if (settled) return;
      outputBytes += chunk.length;
      if (outputBytes > maxOutputBytes) {
        stop(new BinaryCallError('CineGo response exceeds the output size limit.', 'response_too_large'));
        return;
      }
      output.push(chunk);
    });
    child.stderr.on('data', (chunk: Buffer) => {
      stderrBytes += chunk.length;
      if (stderrBytes > 64 * 1024) {
        stop(new BinaryCallError('CineGo diagnostic output exceeds 64 KiB.', 'response_too_large'));
      }
    });
    child.stdin.on('error', (error: NodeJS.ErrnoException) => {
      // An early process exit commonly closes stdin. Its exit envelope is handled below.
      if (error.code !== 'EPIPE' && error.code !== 'ERR_STREAM_DESTROYED') {
        stop(new BinaryCallError('Could not send the request to CineGo.', 'binary_error'));
      }
    });
    child.on('close', (code) => {
      if (forceKillTimer) clearTimeout(forceKillTimer);
      if (settled) return;
      cleanup();
      try {
        const result = resultFromEnvelope(Buffer.concat(output).toString('utf8'), code, request.operation);
        settled = true;
        resolve(result);
      } catch (error) {
        fail(error instanceof Error ? error : new Error(String(error)));
      }
    });

    timeoutTimer = setTimeout(() => {
      stop(new BinaryCallError(`CineGo exceeded its ${timeoutMs} ms process timeout.`, 'timeout', { retryable: true }));
    }, timeoutMs);
    timeoutTimer.unref();
    options.signal?.addEventListener('abort', onAbort, { once: true });
    if (options.signal?.aborted) onAbort();
    if (!settled) child.stdin.end(input + '\n');
  });
}
