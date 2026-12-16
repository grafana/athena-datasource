import React from 'react';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { ConfigEditor } from './ConfigEditor';
import { mockDatasourceOptions } from './__mocks__/datasource';
import { select } from 'react-select-event';
import { selectors } from 'tests/selectors';
import { AwsAuthType } from '@grafana/aws-sdk';
import * as runtime from '@grafana/runtime';
import userEvent from '@testing-library/user-event';
import { EFFECTIVE_ENGINE_VERSION_ATHENA_V3, EFFECTIVE_ENGINE_VERSION_DUCKDB } from 'types';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  usePluginInteractionReporter: () => jest.fn(),
  getAppEvents: () => ({
    subscribe: () => ({ unsubscribe: jest.fn() }),
  }),
  getBackendSrv: jest.fn(),
}));

const resourceName = 'foo';

const typeCustomValue = async (selectEl: HTMLElement, value: string) => {
  await userEvent.click(selectEl);
  await userEvent.type(selectEl, value);
  await userEvent.keyboard('{Enter}');
};
const props = mockDatasourceOptions;

const setUpMockBackendServer = (mockBackendSrv: { put: () => void; post: () => void }) => {
  jest.mocked(runtime.getBackendSrv).mockReturnValue(mockBackendSrv as unknown as runtime.BackendSrv);
};

describe('ConfigEditor', () => {
  it('should save and request catalogs', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue([resourceName]),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);

    const selectEl = screen.getByLabelText(selectors.components.ConfigEditor.catalog.input);
    expect(selectEl).toBeInTheDocument();

    await waitFor(() => select(selectEl, resourceName, { container: document.body }));

    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, catalog: resourceName },
    });
  });

  it('should save and request databases', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue([resourceName]),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);

    const selectEl = screen.getByLabelText(selectors.components.ConfigEditor.database.input);
    expect(selectEl).toBeInTheDocument();

    await waitFor(() => select(selectEl, resourceName, { container: document.body }));

    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, database: resourceName },
    });
  });

  it('should save and request workgroups', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue([resourceName]),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);

    const selectEl = screen.getByLabelText(selectors.components.ConfigEditor.workgroup.input);
    expect(selectEl).toBeInTheDocument();

    await waitFor(() => select(selectEl, resourceName, { container: document.body }));

    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, workgroup: resourceName },
    });
  });

  it.each([
    ['database', selectors.components.ConfigEditor.database.input],
    ['workgroup', selectors.components.ConfigEditor.workgroup.input],
  ])('should accept a typed %s when the resource list is empty', async (resource, label) => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue([]),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);

    const selectEl = screen.getByLabelText(label);
    await typeCustomValue(selectEl, 'restricted-name');

    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, [resource]: 'restricted-name' },
    });
  });

  it('should accept a typed database when listing databases is denied', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockRejectedValue(new Error('AccessDeniedException')),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);

    const selectEl = screen.getByLabelText(selectors.components.ConfigEditor.database.input);
    await typeCustomValue(selectEl, 'restricted-db');

    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, database: 'restricted-db' },
    });
  });

  it('should show the output location warning for DuckDB', async () => {
    setUpMockBackendServer({
      put: jest.fn(),
      post: jest.fn().mockResolvedValue(EFFECTIVE_ENGINE_VERSION_DUCKDB),
    });

    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: { ...props.options.jsonData, workgroup: 'duckdb-workgroup' },
        }}
      />
    );

    expect(await screen.findByText('Output Location is ignored for DuckDB workgroups.')).toBeInTheDocument();
  });

  it('should hide the output location warning for Athena v3', async () => {
    const post = jest.fn().mockResolvedValue(EFFECTIVE_ENGINE_VERSION_ATHENA_V3);
    setUpMockBackendServer({ put: jest.fn(), post });

    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: { ...props.options.jsonData, workgroup: 'athena-v3-workgroup' },
        }}
      />
    );

    await waitFor(() => expect(post).toHaveBeenCalled());
    expect(screen.queryByText('Output Location is ignored for DuckDB workgroups.')).not.toBeInTheDocument();
  });

  it('should use an output location', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue([resourceName]),
    });

    const onChange = jest.fn();
    render(<ConfigEditor {...props} onOptionsChange={onChange} />);
    const input = screen.getByTestId(selectors.components.ConfigEditor.OutputLocation.wrapper);
    const bucket = 's3://foo';
    fireEvent.change(input, { target: { value: bucket } });
    expect(onChange).toHaveBeenCalledWith({
      ...props.options,
      jsonData: { ...props.options.jsonData, outputLocation: bucket },
    });
  });

  it('should fetch and display externalId when the auth type is grafana_assume_role', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue({ externalId: 'fake-external-id' }),
    });

    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: {
            ...props.options.jsonData,
            authType: AwsAuthType.GrafanaAssumeRole,
          },
        }}
      />
    );

    // The selected option and the link to the docs both have the same text
    expect(screen.queryAllByText('Grafana Assume Role').length).toBe(2);
    expect(screen.getByRole('link', { name: 'Grafana Assume Role' })).toBeInTheDocument();
    const instructionsButton = await screen.findByRole('button', {
      name: /How to create an IAM role for grafana to assume/i,
    });
    await userEvent.click(instructionsButton);
    expect(screen.queryByText('fake-external-id')).toBeInTheDocument();
  });

  it('gracefully handles when the fetch for external id throws an error', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockRejectedValue('the server exploded for some reason'),
    });

    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: {
            ...props.options.jsonData,
            authType: AwsAuthType.GrafanaAssumeRole,
          },
        }}
      />
    );

    // The selected option and the link to the docs both have the same text
    expect(screen.queryAllByText('Grafana Assume Role').length).toBe(2);
    expect(screen.getByRole('link', { name: 'Grafana Assume Role' })).toBeInTheDocument();
    const instructionsButton = await screen.findByRole('button', {
      name: /How to create an IAM role for grafana to assume/i,
    });
    await userEvent.click(instructionsButton);
    expect(screen.queryByText('External Id is currently unavailable')).toBeInTheDocument();
  });

  it('gracefully handles when the fetch for external id return an empty string', async () => {
    setUpMockBackendServer({
      put: jest.fn().mockResolvedValue({ datasource: {} }),
      post: jest.fn().mockResolvedValue({ externalId: '' }),
    });

    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: {
            ...props.options.jsonData,
            authType: AwsAuthType.GrafanaAssumeRole,
          },
        }}
      />
    );

    // The selected option and the link to the docs both have the same text
    expect(screen.queryAllByText('Grafana Assume Role').length).toBe(2);
    expect(screen.getByRole('link', { name: 'Grafana Assume Role' })).toBeInTheDocument();
    const instructionsButton = await screen.findByRole('button', {
      name: /How to create an IAM role for grafana to assume/i,
    });
    await userEvent.click(instructionsButton);
    expect(screen.queryByText('External Id is currently unavailable')).toBeInTheDocument();
  });

  it('merges grafanaExternalId from save response into options', async () => {
    const mintedExternalId = 'stack-uid-abcdef0123456789';
    const putMock = jest.fn().mockResolvedValue({
      datasource: {
        version: 2,
        jsonData: {
          grafanaExternalId: mintedExternalId,
          usePerDatasourceExternalId: true,
        },
      },
    });

    setUpMockBackendServer({
      put: putMock,
      post: jest.fn().mockResolvedValue([resourceName]),
    });

    const onChange = jest.fn();
    render(
      <ConfigEditor
        {...props}
        options={{
          ...props.options,
          jsonData: {
            ...props.options.jsonData,
            authType: AwsAuthType.GrafanaAssumeRole,
          },
        }}
        onOptionsChange={onChange}
      />
    );

    // Changing region resets saved=false via ConnectionConfig onOptionsChange wrapper.
    const regionSelect = document.getElementById('defaultRegion');
    expect(regionSelect).toBeInTheDocument();
    await select(regionSelect!, 'us-west-2', { container: document.body });

    const selectEl = screen.getByLabelText(selectors.components.ConfigEditor.catalog.input);
    await waitFor(() => select(selectEl, resourceName, { container: document.body }));

    expect(putMock).toHaveBeenCalled();
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        version: 2,
        jsonData: expect.objectContaining({
          grafanaExternalId: mintedExternalId,
          usePerDatasourceExternalId: true,
        }),
      })
    );
  });
});
