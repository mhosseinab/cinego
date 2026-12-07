// SPDX-License-Identifier: Apache-2.0
import type { IDataObject, IExecuteFunctions, INodeExecutionData, INodeType, INodeTypeDescription } from 'n8n-workflow';
import { NodeOperationError } from 'n8n-workflow';
import { BinaryCallError, runBinary } from './binary';
import type { BinaryRequest } from './binary';
import { NORMALIZED_OPERATIONS, NO_ID_OPERATIONS, RAW_OPERATIONS, SEARCH_OPERATIONS } from './operations';

const operationOptions = (operations: readonly string[]) => operations.map((operation) => ({
  name: operation.split('_').map((word) => word === 'imdb' ? 'IMDb' : word[0]!.toUpperCase() + word.slice(1)).join(' '),
  value: operation,
  description: operation,
  action: operation.replaceAll('_', ' '),
}));

interface NodeOptions {
  locale?: string;
  excludeEpisodes?: boolean;
  splitResults?: boolean;
  timeoutSeconds?: number;
}

function outputItems(data: unknown, itemIndex: number, splitResults: boolean): INodeExecutionData[] {
  const values = Array.isArray(data) && splitResults ? data : [data];
  return values.map((value) => ({
    json: value !== null && typeof value === 'object' && !Array.isArray(value)
      ? value as IDataObject
      : { [Array.isArray(value) ? 'data' : 'value']: value } as IDataObject,
    pairedItem: { item: itemIndex },
  }));
}

export class Cinego implements INodeType {
  description: INodeTypeDescription = {
    displayName: 'CineGo IMDb',
    name: 'cinego',
    icon: 'file:cinego.svg',
    group: ['transform'],
    version: 1,
    description: 'Read live IMDb metadata through the CineGo executable',
    defaults: { name: 'CineGo IMDb' },
    inputs: ['main'],
    outputs: ['main'],
    properties: [
      {
        displayName: 'Output Format',
        name: 'format',
        type: 'options',
        noDataExpression: true,
        options: [
          { name: 'Raw', value: 'raw', description: 'Original IMDbPie client payload' },
          { name: 'Normalized', value: 'normalized', description: 'Normalized IMDb title and person objects' },
        ],
        default: 'raw',
      },
      {
        displayName: 'Operation',
        name: 'operation',
        type: 'options',
        noDataExpression: true,
        displayOptions: { show: { format: ['raw'] } },
        options: operationOptions(RAW_OPERATIONS),
        default: 'get_title',
      },
      {
        displayName: 'Operation',
        name: 'operation',
        type: 'options',
        noDataExpression: true,
        displayOptions: { show: { format: ['normalized'] } },
        options: operationOptions(NORMALIZED_OPERATIONS),
        default: 'get_title',
      },
      {
        displayName: 'IMDb ID',
        name: 'id',
        type: 'string',
        default: '',
        placeholder: 'tt0133093',
        required: true,
        description: 'Title ID (tt…) or person ID (nm…), depending on the operation',
        displayOptions: { hide: { operation: NO_ID_OPERATIONS } },
      },
      {
        displayName: 'Query',
        name: 'query',
        type: 'string',
        default: '',
        placeholder: 'The Matrix',
        required: true,
        displayOptions: { show: { operation: SEARCH_OPERATIONS } },
      },
      {
        displayName: 'Season',
        name: 'season',
        type: 'number',
        typeOptions: { minValue: 1, numberPrecision: 0 },
        default: 1,
        required: true,
        displayOptions: { show: { operation: ['get_title_episodes_detailed'] } },
      },
      {
        displayName: 'Episode End Index',
        name: 'limit',
        type: 'number',
        typeOptions: { minValue: 1, numberPrecision: 0 },
        default: 500,
        description: 'Passed to the IMDb API as its end index, not a result count; use Offset for the start index',
        displayOptions: { show: { operation: ['get_title_episodes_detailed'] } },
      },
      {
        displayName: 'Offset',
        name: 'offset',
        type: 'number',
        typeOptions: { minValue: 0, numberPrecision: 0 },
        default: 0,
        displayOptions: { show: { operation: ['get_title_episodes_detailed'] } },
      },
      {
        displayName: 'Region',
        name: 'region',
        type: 'string',
        default: '',
        placeholder: 'US',
        description: 'Optional two-letter country code',
        displayOptions: { show: { operation: ['get_title_episodes_detailed'] } },
      },
      {
        displayName: 'Options',
        name: 'options',
        type: 'collection',
        placeholder: 'Add Option',
        default: {},
        options: [
          { displayName: 'Exclude Episodes', name: 'excludeEpisodes', type: 'boolean', default: false, description: 'Whether to exclude TV episodes from title results' },
          { displayName: 'Locale', name: 'locale', type: 'string', default: '', placeholder: 'en_US', description: 'Leave empty to use the executable’s configured default' },
          { displayName: 'Split Results Into Items', name: 'splitResults', type: 'boolean', default: true, description: 'Whether to return each element of a top-level result array as a separate n8n item' },
          { displayName: 'Timeout (Seconds)', name: 'timeoutSeconds', type: 'number', typeOptions: { minValue: 1, maxValue: 300, numberPrecision: 0 }, default: 30, description: 'Total request deadline; the process has an additional two seconds to exit' },
        ],
      },
    ],
  };

  async execute(this: IExecuteFunctions): Promise<INodeExecutionData[][]> {
    const items = this.getInputData();
    const result: INodeExecutionData[] = [];
    const signal = this.getExecutionCancelSignal();

    for (let itemIndex = 0; itemIndex < items.length; itemIndex++) {
      try {
        const format = this.getNodeParameter('format', itemIndex, 'raw') as string;
        const operation = this.getNodeParameter('operation', itemIndex) as string;
        const options = this.getNodeParameter('options', itemIndex, {}) as NodeOptions;
        const supported: readonly string[] = format === 'normalized' ? NORMALIZED_OPERATIONS : RAW_OPERATIONS;
        if ((format !== 'raw' && format !== 'normalized') || !supported.includes(operation)) {
          throw new BinaryCallError(`Operation ${operation} is not available in ${format} format.`, 'invalid_operation');
        }
        const timeout = options.timeoutSeconds ?? 30;
        if (!Number.isInteger(timeout) || timeout < 1 || timeout > 300) {
          throw new BinaryCallError('Timeout must be a whole number between 1 and 300 seconds.', 'invalid_input');
        }
        const request: BinaryRequest = {
          operation,
          format,
          timeout_seconds: timeout,
          exclude_episodes: options.excludeEpisodes ?? false,
        };
        if (options.locale) request.locale = options.locale;
        if (!NO_ID_OPERATIONS.includes(operation)) {
          request.id = (this.getNodeParameter('id', itemIndex) as string).trim();
        }
        if (SEARCH_OPERATIONS.includes(operation)) {
          request.query = this.getNodeParameter('query', itemIndex) as string;
        }
        if (operation === 'get_title_episodes_detailed') {
          request.season = this.getNodeParameter('season', itemIndex, 1) as number;
          request.limit = this.getNodeParameter('limit', itemIndex, 500) as number;
          request.offset = this.getNodeParameter('offset', itemIndex, 0) as number;
          const region = this.getNodeParameter('region', itemIndex, '') as string;
          if (region) request.region = region;
        }
        const data = await runBinary(request, { signal });
        result.push(...outputItems(data, itemIndex, options.splitResults ?? true));
      } catch (error) {
        const failure = error instanceof BinaryCallError
          ? error.details
          : { code: 'node_error', message: error instanceof Error ? error.message : String(error), retryable: false };
        if (failure.code !== 'canceled' && !signal?.aborted && this.continueOnFail()) {
          result.push({ json: { error: { ...failure } }, pairedItem: { item: itemIndex } });
          continue;
        }
        throw new NodeOperationError(this.getNode(), error instanceof Error ? error : new Error(failure.message), {
          itemIndex,
          description: `CineGo: ${failure.code}`,
        });
      }
    }
    return [result];
  }
}
