import React, { FormEvent, useCallback, useEffect, useState } from 'react';
import { DataSourcePluginOptionsEditorProps, DataSourceSettings, GrafanaTheme2, SelectableValue } from '@grafana/data';
import {
  AthenaDataSourceOptions,
  AthenaDataSourceSecureJsonData,
  AthenaDataSourceSettings,
  defaultKey,
  EFFECTIVE_ENGINE_VERSION_DUCKDB,
} from './types';
import { config, getBackendSrv } from '@grafana/runtime';
import { AwsAuthType, ConfigSelect, ConnectionConfig, Divider } from '@grafana/aws-sdk';
import { selectors } from 'tests/selectors';
import { ConfigSection, DataSourceDescription } from '@grafana/plugin-ui';
import { Alert, Field, Input, SecureSocksProxySettings, useStyles2 } from '@grafana/ui';
import { gte } from 'semver';
import { css } from '@emotion/css';

type Props = DataSourcePluginOptionsEditorProps<AthenaDataSourceOptions, AthenaDataSourceSecureJsonData>;

export type ResourceType = 'catalog' | 'database' | 'workgroup';

export function ConfigEditor(props: Props) {
  const baseURL = `/api/datasources/uid/${props.options.uid}`;
  const resourcesURL = `${baseURL}/resources`;
  const [saved, setSaved] = useState(!!props.options.jsonData.defaultRegion);
  const [externalId, setExternalId] = useState('');
  const [isDuckDB, setIsDuckDB] = useState(false);
  const styles = useStyles2(getStyles);

  const saveOptions = async () => {
    if (saved) {
      return;
    }
    await getBackendSrv()
      .put(baseURL, props.options)
      .then((result: { datasource: AthenaDataSourceSettings }) => {
        const ds = result.datasource;
        props.onOptionsChange({
          ...props.options,
          ...ds,
          version: ds.version,
          jsonData: {
            ...props.options.jsonData,
            ...ds.jsonData,
          },
          secureJsonFields: ds.secureJsonFields ?? props.options.secureJsonFields,
        });
      });
    setSaved(true);
  };

  // Catalogs
  const fetchCatalogs = async () => {
    const res: string[] = await getBackendSrv().post(resourcesURL + '/catalogs', {
      region: defaultKey,
    });
    return res;
  };
  // Databases and workgroups accept typed values, so a role that is not allowed
  // to list them gets an empty menu instead of an unhandled error.
  const fetchDatabases = async () => {
    try {
      const loadedDatabases: string[] = await getBackendSrv().post(resourcesURL + '/databases', {
        region: defaultKey,
        catalog: props.options.jsonData.catalog,
      });
      return loadedDatabases;
    } catch {
      return [];
    }
  };
  const fetchWorkgroups = async () => {
    try {
      const loadedWorkgroups: string[] = await getBackendSrv().post(resourcesURL + '/workgroups', {
        region: defaultKey,
      });
      return loadedWorkgroups;
    } catch {
      return [];
    }
  };

  const fetchExternalId = useCallback(async () => {
    try {
      const response = await getBackendSrv().post(resourcesURL + '/externalId', {});
      setExternalId(response.externalId);
    } catch {
      setExternalId('');
    }
  }, [resourcesURL]);

  useEffect(() => {
    if (props.options.jsonData.authType === AwsAuthType.GrafanaAssumeRole) {
      fetchExternalId();
    }
  }, [props.options.jsonData.authType, fetchExternalId]);

  useEffect(() => {
    const workgroup = props.options.jsonData.workgroup;
    if (!workgroup) {
      setIsDuckDB(false);
      return;
    }
    let active = true;
    getBackendSrv()
      .post<string>(resourcesURL + '/workgroupEngineVersion', { workgroup })
      .then((version) => active && setIsDuckDB(version === EFFECTIVE_ENGINE_VERSION_DUCKDB))
      .catch(() => active && setIsDuckDB(false));
    return () => {
      active = false;
    };
  }, [props.options.jsonData.workgroup, resourcesURL]);

  const onOptionsChange = (options: DataSourceSettings<AthenaDataSourceOptions, AthenaDataSourceSecureJsonData>) => {
    setSaved(false);
    props.onOptionsChange(options);
  };

  const onChange = (resource: ResourceType) => (e: SelectableValue<string> | null) => {
    const value = e?.value ?? '';
    props.onOptionsChange({
      ...props.options,
      jsonData: {
        ...props.options.jsonData,
        [resource]: value,
      },
    });
  };

  const onChangeOutputLocation = (e: FormEvent<HTMLInputElement>) => {
    const value = e.currentTarget.value;
    props.onOptionsChange({
      ...props.options,
      jsonData: {
        ...props.options.jsonData,
        outputLocation: value,
      },
    });
  };

  const { onOptionsChange: _, ...inputProps } = props;

  return (
    <div className={styles.formStyles}>
      <DataSourceDescription
        dataSourceName="Amazon Athena"
        docsLink="https://grafana.com/grafana/plugins/grafana-athena-datasource/"
      />
      <Divider />
      <ConnectionConfig {...props} onOptionsChange={onOptionsChange} externalId={externalId} />
      {config.secureSocksDSProxyEnabled && gte(config.buildInfo.version, '10.0.0') && (
        <SecureSocksProxySettings options={props.options} onOptionsChange={onOptionsChange} />
      )}
      <Divider />
      <ConfigSection title="Athena Details">
        <Field
          label={selectors.components.ConfigEditor.catalog.input}
          htmlFor="catalog"
          data-testid={selectors.components.ConfigEditor.catalog.wrapper}
        >
          <ConfigSelect
            {...props}
            id="catalog"
            value={props.options.jsonData.catalog ?? ''}
            onChange={onChange('catalog')}
            fetch={fetchCatalogs}
            label={selectors.components.ConfigEditor.catalog.input}
            saveOptions={saveOptions}
          />
        </Field>
        <Field
          label={selectors.components.ConfigEditor.database.input}
          htmlFor="database"
          data-testid={selectors.components.ConfigEditor.database.wrapper}
        >
          <ConfigSelect
            {...props}
            id="database"
            value={props.options.jsonData.database ?? ''}
            onChange={onChange('database')}
            fetch={fetchDatabases}
            label={selectors.components.ConfigEditor.database.input}
            dependencies={[props.options.jsonData.catalog || '']}
            saveOptions={saveOptions}
            allowCustomValue
          />
        </Field>
        <Field
          label={selectors.components.ConfigEditor.workgroup.input}
          htmlFor="workgroup"
          data-testid={selectors.components.ConfigEditor.workgroup.wrapper}
        >
          <ConfigSelect
            {...props}
            id="workgroup"
            value={props.options.jsonData.workgroup ?? ''}
            onChange={onChange('workgroup')}
            fetch={fetchWorkgroups}
            label={selectors.components.ConfigEditor.workgroup.input}
            saveOptions={saveOptions}
            allowCustomValue
          />
        </Field>
        {isDuckDB && <Alert severity="warning" title="Output Location is ignored for DuckDB workgroups." />}
        <Field
          label={selectors.components.ConfigEditor.OutputLocation.input}
          description="Optional. If not specified, the default query result location from the Workgroup configuration will be used."
          htmlFor="outputLocation"
        >
          <Input
            {...inputProps}
            id="outputLocation"
            placeholder="s3://"
            value={props.options.jsonData.outputLocation ?? ''}
            onChange={onChangeOutputLocation}
            data-testid={selectors.components.ConfigEditor.OutputLocation.wrapper}
          />
        </Field>
      </ConfigSection>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  formStyles: css({
    maxWidth: theme.spacing(50),
  }),
});
